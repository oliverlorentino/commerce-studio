package transport

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"encoding/json"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"math"
	"strconv"
	"strings"
)

func validImage(data []byte) bool {
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width > 16384 || cfg.Height > 16384 || cfg.Width*cfg.Height > 16_777_216 {
		return false
	}
	_, _, err = image.Decode(bytes.NewReader(data))
	return err == nil
}

// Validate the GLB container before it can reach the browser's scene loader.
// Only self-contained glTF 2 models with an embedded BIN chunk are accepted.
func validGLB(data []byte) bool {
	le := binary.LittleEndian
	if len(data) < 28 || string(data[:4]) != "glTF" || le.Uint32(data[4:]) != 2 || int(le.Uint32(data[8:])) != len(data) || string(data[16:20]) != "JSON" {
		return false
	}
	size := int(le.Uint32(data[12:]))
	if size <= 0 || size%4 != 0 || size > len(data)-28 {
		return false
	}
	bin := data[20+size:]
	if string(bin[4:8]) != "BIN\x00" || int(le.Uint32(bin)) != len(bin)-8 || len(bin)%4 != 0 {
		return false
	}
	var doc struct {
		Asset  struct{ Version string }
		Meshes []struct {
			Primitives []struct{ Attributes map[string]int }
		}
		Buffers []struct {
			URI        string
			ByteLength int
		}
		Images []struct {
			URI        string
			BufferView *int
		}
		Accessors []struct{ Count int }
	}
	if json.Unmarshal(data[20:20+size], &doc) != nil || doc.Asset.Version != "2.0" || len(doc.Meshes) == 0 || len(doc.Buffers) != 1 {
		return false
	}
	buffer := doc.Buffers[0]
	if buffer.URI != "" || buffer.ByteLength <= 0 || buffer.ByteLength > len(bin)-8 || len(bin)-8-buffer.ByteLength > 3 {
		return false
	}
	for _, item := range doc.Images {
		if item.URI != "" || item.BufferView == nil {
			return false
		}
	}
	for _, a := range doc.Accessors {
		if a.Count < 1 || a.Count > len(bin) {
			return false
		}
	}
	for _, mesh := range doc.Meshes {
		if len(mesh.Primitives) == 0 {
			return false
		}
		for _, primitive := range mesh.Primitives {
			pos, ok := primitive.Attributes["POSITION"]
			if !ok || pos < 0 || pos >= len(doc.Accessors) {
				return false
			}
		}
	}
	return true
}

func validSTL(data []byte) bool {
	if len(data) >= 84 && 84+int64(binary.LittleEndian.Uint32(data[80:84]))*50 == int64(len(data)) {
		if len(data) == 84 {
			return false
		}
		for offset := 84; offset < len(data); offset += 50 {
			for i := offset; i < offset+48; i += 4 {
				if binary.LittleEndian.Uint32(data[i:])&0x7f800000 == 0x7f800000 {
					return false
				}
			}
		}
		return true
	}
	if bytes.IndexByte(data, 0) != -1 {
		return false
	}
	scan := bufio.NewScanner(bytes.NewReader(data))
	state, faces := 0, 0
	for scan.Scan() {
		fields := strings.Fields(scan.Text())
		if len(fields) == 0 {
			continue
		}
		switch state {
		case 0:
			if fields[0] != "solid" {
				return false
			}
		case 1:
			if fields[0] == "endsolid" {
				state = 0
				continue
			}
			if len(fields) != 5 || fields[0] != "facet" || fields[1] != "normal" || !vector(fields[2:]) {
				return false
			}
		case 2:
			if len(fields) != 2 || fields[0] != "outer" || fields[1] != "loop" {
				return false
			}
		case 3, 4, 5:
			if len(fields) != 4 || fields[0] != "vertex" || !vector(fields[1:]) {
				return false
			}
		case 6:
			if len(fields) != 1 || fields[0] != "endloop" {
				return false
			}
		case 7:
			if len(fields) != 1 || fields[0] != "endfacet" {
				return false
			}
			faces++
			state = 1
			continue
		}
		state++
	}
	return scan.Err() == nil && state == 0 && faces > 0
}
func vector(values []string) bool {
	for _, s := range values {
		v, err := strconv.ParseFloat(s, 32)
		if err != nil || math.IsInf(v, 0) || math.IsNaN(v) {
			return false
		}
	}
	return true
}
