package prices

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"hash"
	"io"
	"os"
	"path/filepath"

	"github.com/parquet-go/parquet-go"
	"github.com/parquet-go/parquet-go/compress/zstd"
)

// The shard format. Each option is fixed, because the same rows must give the
// same bytes on every machine:
//
//   - PLAIN encoding for every column. parquet-go's dictionary encoding packs
//     its indexes with assembly on amd64 that splits runs differently from
//     its Go code, so a dictionary-encoded shard has other bytes on arm64; and
//     with the attribute table it saves nothing zstd does not.
//   - zstd at the default level, which gives the same bytes on both.
//   - a fixed number of rows per row group, which also bounds the memory a
//     reader holds;
//   - created_by names the format, never the binary, so a new release of
//     Costroid writes the same shard for the same prices.
//
// A group's writer sorts the rows before they reach a shard, so the same
// prices give the same bytes in whatever order the provider lists them.
const (
	rowsPerRowGroup = 4096
	shardFormat     = "costroid price-bundle"
	shardVersion    = "2"
	// MediaType is a shard's type in the manifest.
	MediaType = "application/vnd.apache.parquet"
)

// writer writes one Parquet file of a bundle and counts what it wrote.
type writer[T any] struct {
	file    io.Writer
	digest  hash.Hash
	bytes   int64
	rows    int64
	pending []T
	parquet *parquet.GenericWriter[T]
}

// batch is how many rows a writer hands parquet-go at once.
const batch = 1024

func newWriter[T any](w io.Writer) *writer[T] {
	s := &writer[T]{file: w, digest: sha256.New()}
	s.parquet = parquet.NewGenericWriter[T](writerFunc(s.write),
		parquet.DefaultEncoding(&parquet.Plain),
		parquet.Compression(&zstd.Codec{Level: zstd.SpeedDefault}),
		parquet.MaxRowsPerRowGroup(rowsPerRowGroup),
		createdBy(shardFormat+" version "+shardVersion),
	)
	return s
}

func (s *writer[T]) write(p []byte) (int, error) {
	n, err := s.file.Write(p)
	s.digest.Write(p[:n])
	s.bytes += int64(n)
	return n, err
}

func (s *writer[T]) add(row T) error {
	s.pending = append(s.pending, row)
	s.rows++
	if len(s.pending) == batch {
		return s.flush()
	}
	return nil
}

func (s *writer[T]) flush() error {
	if _, err := s.parquet.Write(s.pending); err != nil {
		return fmt.Errorf("write a price shard: %w", err)
	}
	clear(s.pending)
	s.pending = s.pending[:0]
	return nil
}

func (s *writer[T]) close() (Written, error) {
	if err := s.flush(); err != nil {
		return Written{}, err
	}
	if err := s.parquet.Close(); err != nil {
		return Written{}, fmt.Errorf("write a price shard: %w", err)
	}
	return Written{Bytes: s.bytes, Rows: s.rows, SHA256: hex.EncodeToString(s.digest.Sum(nil))}, nil
}

// Written is what a writer wrote.
type Written struct {
	Bytes  int64
	Rows   int64
	SHA256 string
}

// AttributeSet is one row of a group's attribute table: a product's
// attributes, and the place every row that states them names.
type AttributeSet struct {
	AttrSetId     int64  `parquet:"x_CostroidAttrSetId"`
	SkuAttributes string `parquet:"x_CostroidSkuAttributes"`
}

var (
	rowSchema   = parquet.SchemaOf(Row{})
	tableSchema = parquet.SchemaOf(AttributeSet{})
)

// createdBy sets a shard's created_by as the Parquet format writes it, with
// no build, which parquet-go's own option always adds.
type createdBy string

func (c createdBy) ConfigureWriter(config *parquet.WriterConfig) { config.CreatedBy = string(c) }

type writerFunc func([]byte) (int, error)

func (f writerFunc) Write(p []byte) (int, error) { return f(p) }

// ReadShard reads every row of the shard at path, with each row's attributes
// from the attribute table beside it. It checks nothing against a manifest:
// Open does that before it reads a shard.
func ReadShard(path string) ([]Row, error) {
	table, err := readAll[AttributeSet](filepath.Join(filepath.Dir(path), AttributesFile), tableSchema)
	if err != nil {
		return nil, err
	}
	rows, err := readAll[Row](path, rowSchema)
	if err != nil {
		return nil, err
	}
	for i := range rows {
		id := rows[i].AttrSetId
		if id < 0 || id >= int64(len(table)) {
			return nil, fmt.Errorf("%s: price %s names attribute set %d, and the table holds %d", path, rows[i].SkuPriceId, id, len(table))
		}
		rows[i].SkuAttributes = table[id].SkuAttributes
	}
	return rows, nil
}

// readAll reads every row of the Parquet file at path, refusing columns
// other than schema's.
func readAll[T any](path string, schema *parquet.Schema) (rows []T, err error) {
	defer refusePanic(&err)
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	file, err := openParquet(data, schema)
	if err != nil {
		return nil, err
	}
	reader := parquet.NewGenericReader[T](file)
	defer reader.Close()
	rows = make([]T, file.NumRows())
	n, err := reader.Read(rows)
	if err != nil && !errors.Is(err, io.EOF) {
		return nil, fmt.Errorf("read a price shard: %w", err)
	}
	if n != len(rows) {
		return nil, fmt.Errorf("read a price shard: %d of its %d rows", n, len(rows))
	}
	return rows, nil
}

// openParquet opens a shard's bytes and refuses columns other than the
// format's.
func openParquet(data []byte, schema *parquet.Schema) (file *parquet.File, err error) {
	defer refusePanic(&err)
	file, err = parquet.OpenFile(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, fmt.Errorf("not a price shard: %w", err)
	}
	if !parquet.EqualNodes(file.Schema(), schema) {
		return nil, errors.New("not a price shard of this format: its columns differ")
	}
	return file, nil
}

// refusePanic turns a panic of the Parquet reader into an error of the function
// that defers it. The reader panics on a page whose header states a count that
// no page can have, as in a file that somebody made for it.
func refusePanic(err *error) {
	if said := recover(); said != nil {
		*err = fmt.Errorf("the Parquet reader cannot read it: %v", said)
	}
}
