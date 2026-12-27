package config

import "testing"

func FuzzReadClusters(f *testing.F) {
	f.Add([]byte("version: 1\nkubernetes:\n  production:\n    region: eu-central-1\n    node: m7g.xlarge\n"))
	f.Add([]byte("kubernetes: &a {x: *a}\n"))
	f.Fuzz(func(t *testing.T, data []byte) { _, _, _ = ReadClusters(data) })
}
