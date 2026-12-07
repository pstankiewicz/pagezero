package settings

import "testing"

func TestUltimate(t *testing.T) {
	s, _, err := Parse([]byte("[ultimate]\nhost = \"192.168.1.64:8080\"\npassword = \"pw\"\ntimeout_seconds = 5\n"))
	if err != nil {
		t.Fatal(err)
	}
	c := s.Ultimate.Config()
	if c.Host != "192.168.1.64:8080" || c.Password != "pw" || c.Timeout.Seconds() != 5 {
		t.Fatalf("got %+v", c)
	}
	for _, bad := range []string{
		"host = \"http://u:p@10.0.0.1\"", "host = \"10.0.0.1/x\"", "host = \"8.8.8.8\"", "host = \"a b\"",
		"password = \"a\\nb\"", "timeout_seconds = -1", "timeout_seconds = 500",
	} {
		if _, _, err := Parse([]byte("[ultimate]\n" + bad + "\n")); err == nil {
			t.Errorf("%s accepted", bad)
		}
	}
	if s, _, err := Parse([]byte("")); err != nil || s.Ultimate != (Ultimate{}) {
		t.Fatalf("default %+v, %v", s.Ultimate, err)
	}
}
