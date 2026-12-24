package basket

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/rand"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

func TestAPluginTravelsWholeAndStaysInItsFolder(t *testing.T) {
	from := t.TempDir()
	if err := os.MkdirAll(filepath.Join(from, "tools"), 0o700); err != nil {
		t.Fatal(err)
	}
	os.WriteFile(filepath.Join(from, "plugin.json"), []byte("{}"), 0o600)
	os.WriteFile(filepath.Join(from, "tools", "run.py"), []byte("print(1)"), 0o700)
	packed, err := PackPlugin(from)
	if err != nil {
		t.Fatal(err)
	}
	if err := (Request{Kind: Gift, Text: "Tides", Plugin: packed}).Validate(); err != nil {
		t.Fatal(err)
	}
	to := t.TempDir()
	if err := UnpackPlugin(packed, to); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(filepath.Join(to, "tools", "run.py"))
	if err != nil || runtime.GOOS != "windows" && info.Mode().Perm()&0o100 == 0 { // Windows files have no such mark
		t.Fatal("the program cannot run", err)
	}
	for _, path := range []string{"../out", "/etc/x", "a/../../b", ""} {
		raw, _ := json.Marshal([]GiftFile{{Path: path, Data: []byte("x")}})
		var bad bytes.Buffer
		writer := gzip.NewWriter(&bad)
		writer.Write(raw)
		writer.Close()
		if (Request{Kind: Gift, Text: "Bad", Plugin: bad.Bytes()}).Validate() == nil || UnpackPlugin(bad.Bytes(), t.TempDir()) == nil {
			t.Fatalf("%q left its folder", path)
		}
	}
	for _, bad := range []Request{{Kind: Gift, Text: "No files"}, {Kind: Gift, Plugin: packed}, {Kind: Question, Text: "hi", Plugin: packed}, {Kind: Setup, Plugin: packed}} {
		if bad.Validate() == nil {
			t.Fatalf("accepted %q", bad.Kind)
		}
	}
	noise := make([]byte, 40<<10)
	rand.Read(noise)
	os.WriteFile(filepath.Join(from, "big.bin"), noise, 0o600)
	if _, err := PackPlugin(from); err != errGiftSize {
		t.Fatal("a plugin that does not fit in a letter must be refused before sending", err)
	}
}

func TestTheLargestPluginStillFitsInOneLetterAndWaitsForAYes(t *testing.T) {
	c := &clock{time.Date(2030, 1, 2, 9, 0, 0, 0, time.UTC)}
	ana, ben, box := bag(t, c), bag(t, c), &Memory{}
	benID, anaID := pair(t, box, ana, ben)
	from := t.TempDir()
	noise := make([]byte, 4<<10)
	rand.Read(noise)
	os.WriteFile(filepath.Join(from, "a"), noise, 0o600)
	packed, err := PackPlugin(from)
	for err == nil { // grow to the limit
		noise = append(noise, make([]byte, 64)...)
		rand.Read(noise[len(noise)-64:])
		os.WriteFile(filepath.Join(from, "a"), noise, 0o600)
		var next []byte
		if next, err = PackPlugin(from); err == nil {
			packed = next
		}
	}
	if len(packed) < maxGift-200 {
		t.Fatal("did not reach the limit", len(packed))
	}
	if _, err := ana.Send(benID, Request{Kind: Gift, Text: "Tides", Plugin: packed}); err != nil {
		t.Fatal(err)
	}
	if sent := view(t, ana).Outgoing; len(sent) != 1 || sent[0].Request.Plugin != nil {
		t.Fatal("the sender kept a second copy")
	}
	if err := ben.SetRule(anaID, Gift, Allow); err == nil {
		t.Fatal("a plugin must never be accepted by itself")
	}
	deliver(t, box, func(context.Context, Request) (Response, error) {
		t.Fatal("answered without the person")
		return Response{}, nil
	}, ana, ben)
	waiting := view(t, ben).Incoming
	if len(waiting) != 1 || !bytes.Equal(waiting[0].Request.Plugin, packed) {
		t.Fatalf("%d waiting", len(waiting))
	}
	if err := ben.Answer(waiting[0].ID, Response{Text: "Added it."}); err != nil {
		t.Fatal(err)
	}
	deliver(t, box, nil, ben, ana)
	if got := view(t, ana).Outgoing[0].Reply; got == nil || got.Text != "Added it." {
		t.Fatalf("%+v", got)
	}
}
