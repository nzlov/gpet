package gtk4app

import (
	"testing"
	"time"

	"gpet/internal/contracts"
	"gpet/internal/petpack"
	gpetruntime "gpet/internal/runtime"
	"gpet/internal/settings"
)

func TestSnapshotSinkCanReadSpriteSheet(t *testing.T) {
	pack := &petpack.Pack{
		Assets: petpack.Assets{
			Sheet: "spritesheet.webp",
		},
	}
	app := NewRuntimeApp("", settings.Defaults(), pack, gpetruntime.New())
	done := make(chan struct{})

	app.SetSnapshotSink(func(_ contracts.RuntimeSnapshot) {
		_, _ = app.SpriteSheet()
		close(done)
	})

	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("snapshot sink blocked while reading sprite sheet")
	}
}
