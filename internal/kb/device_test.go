package kb

import (
	"errors"
	"os"
	"testing"
)

// Reads the real keyboard. It writes nothing to it.
func TestReadKeyboard(t *testing.T) {
	if os.Getenv("SK61") == "" {
		t.Skip("set SK61=1 to read the connected keyboard")
	}
	i, err := Read()
	if errors.Is(err, ErrBusy) {
		t.Skip(err)
	}
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("%+v", i)
}
