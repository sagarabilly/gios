package config

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

const good = "0123456789abcdef0123"

func open(t *testing.T) *File {
	f, err := Open(filepath.Join(t.TempDir(), "gios.cfg"))
	if err != nil {
		t.Fatal(err)
	}
	return f
}

func TestKeysAreKeptAndSwitchedOff(t *testing.T) {
	f := open(t)
	if f.Key("finnhub") != "" || (*File)(nil).Key("finnhub") != "" {
		t.Error("a key out of nothing")
	}
	if f.SetKey("nobody", good) != ErrUnknown || f.SetKey("finnhub", "two words are no key") != ErrShape || f.SetKey("finnhub", "short\nnasa.key=x") != ErrShape {
		t.Error("nonsense was kept as a key")
	}
	if err := f.SetKey("finnhub", " "+good+" "); err != nil || f.Key("finnhub") != good {
		t.Error(err, f.Key("finnhub"))
	}
	if err := f.Use("finnhub", false); err != nil || f.Key("finnhub") != "" || !f.List()[0].Kept || f.List()[0].Used {
		t.Error("switched off, a key stays but is not used", err)
	}
	again, err := Open(f.Path)
	if err != nil || again.Key("finnhub") != "" || again.Use("finnhub", true) != nil || again.Key("finnhub") != good {
		t.Error("the file does not remember", err)
	}
	if again.SetKey("finnhub", "") != nil || again.List()[0].Kept {
		t.Error("a key was not forgotten")
	}
}

func TestEditedByHand(t *testing.T) {
	f := open(t)
	b, _ := os.ReadFile(f.Path)
	mine := "\ufeff" + strings.ReplaceAll(strings.Replace(string(b), "finnhub.key =", "# my own note\nFinnhub.Key = \""+good+"\"", 1), "\n", "\r\n") + "something.else = 7"
	if err := os.WriteFile(f.Path, []byte(mine), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := f.Reload(); !slices.Equal(got, []string{"finnhub"}) || f.Key("finnhub") != good {
		t.Errorf("%v, %q", got, f.Key("finnhub"))
	}
	if f.Reload() != nil {
		t.Error("nothing has changed since")
	}
	if err := f.SetKey("nasa", good); err != nil {
		t.Fatal(err)
	}
	b, _ = os.ReadFile(f.Path)
	for _, want := range []string{"# my own note\r\n", "something.else = 7", "nasa.key = " + good + "\r\n", good + "\""} {
		if !strings.Contains(string(b), want) {
			t.Errorf("%q was lost", want)
		}
	}
	_ = os.WriteFile(f.Path, nil, 0o600) // an editor in the middle of saving
	if f.Reload() != nil || f.Key("finnhub") != good {
		t.Error("an empty file wiped the settings")
	}
}

func TestStateHoldsNoKey(t *testing.T) {
	f := open(t)
	_ = os.WriteFile(f.Path, []byte("finnhub.key = not a key\n"), 0o600)
	f.Reload()
	if s := f.List()[0]; s.Problem == "" || strings.Contains(s.Problem, "not a key") || f.Key("finnhub") != "" {
		t.Errorf("%+v", s)
	}
}
