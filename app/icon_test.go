package main

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"image/png"
	"os"
	"testing"
)

func TestCrossPlatformAppIconsConfiguredAndValid(t *testing.T) {
	raw, err := os.ReadFile("mygo.json")
	if err != nil {
		t.Fatalf("read mygo.json: %v", err)
	}
	var cfg struct {
		Icon    string `json:"icon"`
		Windows struct {
			Icon string `json:"icon"`
		} `json:"windows"`
	}
	if err := json.Unmarshal(raw, &cfg); err != nil {
		t.Fatalf("parse mygo.json: %v", err)
	}
	if cfg.Icon == "" {
		t.Fatal("mygo.json must configure top-level icon for macOS, Linux, and fallback platforms")
	}
	if cfg.Windows.Icon == "" {
		t.Fatal("mygo.json must configure windows.icon for Windows builds")
	}

	// Verify master square PNG (macOS .icns, Linux hicolor PNGs, web, fallback).
	pngData, err := os.ReadFile(cfg.Icon)
	if err != nil {
		t.Fatalf("read %s: %v", cfg.Icon, err)
	}
	imCfg, err := png.DecodeConfig(bytes.NewReader(pngData))
	if err != nil {
		t.Fatalf("decode %s: %v", cfg.Icon, err)
	}
	if imCfg.Width != imCfg.Height || imCfg.Width < 1024 {
		t.Fatalf("icon %s is %dx%d, want square >= 1024x1024", cfg.Icon, imCfg.Width, imCfg.Height)
	}

	// Verify Windows multi-size ICO header and embedded PNG frames.
	icoData, err := os.ReadFile(cfg.Windows.Icon)
	if err != nil {
		t.Fatalf("read %s: %v", cfg.Windows.Icon, err)
	}
	le := binary.LittleEndian
	if len(icoData) < 6 || le.Uint16(icoData[0:2]) != 0 || le.Uint16(icoData[2:4]) != 1 {
		t.Fatalf("%s has invalid ICO header", cfg.Windows.Icon)
	}
	count := int(le.Uint16(icoData[4:6]))
	if count < 5 {
		t.Fatalf("%s has %d icon sizes, want at least 5", cfg.Windows.Icon, count)
	}
	dirEnd := 6 + 16*count
	if len(icoData) < dirEnd {
		t.Fatalf("%s truncated ICO directory", cfg.Windows.Icon)
	}
	for i := range count {
		entry := icoData[6+16*i:]
		sz := int(le.Uint32(entry[8:12]))
		off := int(le.Uint32(entry[12:16]))
		if sz == 0 || off < dirEnd || off+sz > len(icoData) {
			t.Fatalf("%s entry %d out of bounds (off=%d size=%d)", cfg.Windows.Icon, i, off, sz)
		}
		if _, err := png.DecodeConfig(bytes.NewReader(icoData[off : off+sz])); err != nil {
			t.Fatalf("%s entry %d invalid PNG payload: %v", cfg.Windows.Icon, i, err)
		}
	}
}
