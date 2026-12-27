package bill

import "testing"

func FuzzReadTeams(f *testing.F) {
	f.Add([]byte("email,team\na@example.com,core\n"))
	f.Add([]byte("team;email\r\ncore;a@example.com\r\n"))
	f.Fuzz(func(t *testing.T, data []byte) { _, _ = ReadTeams(data, "team") })
}
