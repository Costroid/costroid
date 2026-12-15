package prices

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"hash"
	"io"
	"os"

	"github.com/parquet-go/parquet-go"
	"github.com/parquet-go/parquet-go/compress/zstd"
)

// The shard format. Each option is fixed, because the same rows must give the
// same bytes on every machine:
//
//   - PLAIN encoding for every column. parquet-go's dictionary encoding packs
//     its indexes with assembly on amd64 that splits runs differently from
//     its Go code, so a dictionary-encoded shard has other bytes on arm64.
//   - zstd at the default level, which gives the same bytes on both.
//   - a fixed number of rows per row group, which also bounds the memory a
//     writer holds;
//   - created_by names the format, never the binary, so a new release of
//     Costroid writes the same shard for the same prices.
const (
	rowsPerRowGroup = 4096
	shardFormat     = "costroid price-bundle"
	shardVersion    = "1"
	// MediaType is a shard's type in the manifest.
	MediaType = "application/vnd.apache.parquet"
)

// ShardWriter writes rows to one shard in the order they come and counts
// what it wrote.
type ShardWriter struct {
	file    io.Writer
	digest  hash.Hash
	bytes   int64
	rows    int64
	pending []Row
	parquet *parquet.GenericWriter[Row]
}

// batch is how many rows a shard writer hands parquet-go at once.
const batch = 1024

// NewShardWriter starts a shard on w.
func NewShardWriter(w io.Writer) *ShardWriter {
	s := &ShardWriter{file: w, digest: sha256.New()}
	s.parquet = parquet.NewGenericWriter[Row](writerFunc(s.write),
		parquet.DefaultEncoding(&parquet.Plain),
		parquet.Compression(&zstd.Codec{Level: zstd.SpeedDefault}),
		parquet.MaxRowsPerRowGroup(rowsPerRowGroup),
		createdBy(shardFormat+" version "+shardVersion),
	)
	return s
}

func (s *ShardWriter) write(p []byte) (int, error) {
	n, err := s.file.Write(p)
	s.digest.Write(p[:n])
	s.bytes += int64(n)
	return n, err
}

// Write checks a row and adds it.
func (s *ShardWriter) Write(row Row) error {
	if err := row.Check(); err != nil {
		return err
	}
	s.pending = append(s.pending, row)
	s.rows++
	if len(s.pending) == batch {
		return s.flush()
	}
	return nil
}

func (s *ShardWriter) flush() error {
	if _, err := s.parquet.Write(s.pending); err != nil {
		return fmt.Errorf("write a price shard: %w", err)
	}
	s.pending = s.pending[:0]
	return nil
}

// Close ends the shard and gives what the manifest states of it.
func (s *ShardWriter) Close() (Written, error) {
	if err := s.flush(); err != nil {
		return Written{}, err
	}
	if err := s.parquet.Close(); err != nil {
		return Written{}, fmt.Errorf("write a price shard: %w", err)
	}
	return Written{Bytes: s.bytes, Rows: s.rows, SHA256: hex.EncodeToString(s.digest.Sum(nil))}, nil
}

// Written is what a shard writer wrote.
type Written struct {
	Bytes  int64
	Rows   int64
	SHA256 string
}

var rowSchema = parquet.SchemaOf(Row{})

// createdBy sets a shard's created_by as the Parquet format writes it, with
// no build, which parquet-go's own option always adds.
type createdBy string

func (c createdBy) ConfigureWriter(config *parquet.WriterConfig) { config.CreatedBy = string(c) }

type writerFunc func([]byte) (int, error)

func (f writerFunc) Write(p []byte) (int, error) { return f(p) }

// ReadShard reads every row of the shard at path. It checks nothing against
// a manifest: Open does that before it reads a shard.
func ReadShard(path string) ([]Row, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return nil, err
	}
	return readShard(file, info.Size())
}

func readShard(file io.ReaderAt, size int64) ([]Row, error) {
	opened, err := parquet.OpenFile(file, size)
	if err != nil {
		return nil, fmt.Errorf("not a price shard: %w", err)
	}
	if !parquet.EqualNodes(opened.Schema(), rowSchema) {
		return nil, errors.New("not a price shard of this format: its columns differ")
	}
	reader := parquet.NewGenericReader[Row](opened)
	defer reader.Close()
	rows := make([]Row, opened.NumRows())
	n, err := reader.Read(rows)
	if err != nil && !errors.Is(err, io.EOF) {
		return nil, fmt.Errorf("read a price shard: %w", err)
	}
	if n != len(rows) {
		return nil, fmt.Errorf("read a price shard: %d of its %d rows", n, len(rows))
	}
	return rows, nil
}
