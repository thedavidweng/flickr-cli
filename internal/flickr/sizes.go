package flickr

import (
	"fmt"
	"slices"
	"strings"
)

type Size struct {
	Label  string `json:"label"`
	Width  int    `json:"width"`
	Height int    `json:"height"`
	Source string `json:"source"`
	URL    string `json:"url"`
	Media  string `json:"media"`
}

type VideoStream struct {
	Type   string `json:"type"`
	Width  int    `json:"width"`
	Height int    `json:"height"`
	Source string `json:"source"`
}

// videoPriority orders stream types; lower is higher quality.
var videoPriority = map[string]int{
	"orig":  0,
	"1080p": 1,
	"720p":  2,
	"360p":  3,
	"288p":  4,
	"700":   5,
	"300":   6,
	"100":   7,
}

func SelectBestStream(streams []VideoStream) (VideoStream, error) {
	if len(streams) == 0 {
		return VideoStream{}, fmt.Errorf("no video streams available")
	}

	best := streams[0]
	bestPriority := streamPriority(best.Type)
	for _, stream := range streams[1:] {
		if priority := streamPriority(stream.Type); priority < bestPriority {
			best = stream
			bestPriority = priority
		}
	}
	return best, nil
}

func streamPriority(streamType string) int {
	if priority, ok := videoPriority[streamType]; ok {
		return priority
	}
	return 99
}

var sizeCodeMap = map[string]struct {
	labelContains string
	maxDim        int
}{
	"o":  {labelContains: "Original", maxDim: 0},
	"6k": {labelContains: "", maxDim: 6144},
	"5k": {labelContains: "", maxDim: 5120},
	"4k": {labelContains: "", maxDim: 4096},
	"3k": {labelContains: "", maxDim: 3072},
	"k":  {labelContains: "2048", maxDim: 2048},
	"h":  {labelContains: "1600", maxDim: 1600},
	"l":  {labelContains: "1024", maxDim: 1024},
	"c":  {labelContains: "800", maxDim: 800},
	"z":  {labelContains: "640", maxDim: 640},
	"m":  {labelContains: "Medium", maxDim: 500},
	"n":  {labelContains: "320", maxDim: 320},
	"s":  {labelContains: "Square", maxDim: 75},
	"q":  {labelContains: "Large Square", maxDim: 150},
	"t":  {labelContains: "Thumbnail", maxDim: 100},
}

// SelectSize accepts legacy names (original, large, medium, small) or Flickr
// size codes (o, k, h, l, c, z, m, n, s, q, t).
func SelectSize(sizes []Size, wanted string) (Size, error) {
	if len(sizes) == 0 {
		return Size{}, fmt.Errorf("no sizes available")
	}

	if info, ok := sizeCodeMap[wanted]; ok {
		return selectByCode(sizes, wanted, info)
	}

	switch wanted {
	case "original":
		for _, s := range sizes {
			if s.Label == "Original" {
				return s, nil
			}
		}
		return sizes[len(sizes)-1], nil

	case "large":
		for _, size := range slices.Backward(sizes) {
			if size.Label != "Original" {
				return size, nil
			}
		}
		return sizes[len(sizes)-1], nil

	case "medium":
		for _, s := range sizes {
			if strings.Contains(s.Label, "Medium") {
				return s, nil
			}
		}
		for _, size := range slices.Backward(sizes) {
			if size.Width <= 1024 {
				return size, nil
			}
		}
		return sizes[0], nil

	case "small":
		for _, s := range sizes {
			if strings.Contains(s.Label, "Small") {
				return s, nil
			}
		}
		for _, size := range slices.Backward(sizes) {
			if size.Width <= 640 {
				return size, nil
			}
		}
		return sizes[0], nil

	default:
		return sizes[0], nil
	}
}

func selectByCode(sizes []Size, code string, info struct {
	labelContains string
	maxDim        int
},
) (Size, error) {
	if info.labelContains != "" {
		for _, s := range sizes {
			if strings.Contains(s.Label, info.labelContains) {
				return s, nil
			}
		}
	}

	if info.maxDim > 0 {
		var best Size
		found := false
		for _, s := range sizes {
			if s.Width <= info.maxDim && s.Height <= info.maxDim {
				if !found || s.Width > best.Width {
					best = s
					found = true
				}
			}
		}
		if found {
			return best, nil
		}
	}

	if code == "o" {
		return sizes[len(sizes)-1], nil
	}

	target := info.maxDim
	if target == 0 {
		target = 99999
	}
	best := sizes[0]
	bestDiff := abs(best.Width - target)
	for _, s := range sizes[1:] {
		diff := abs(s.Width - target)
		if diff < bestDiff {
			best = s
			bestDiff = diff
		}
	}
	return best, nil
}

func SelectSizeByMaxDimension(sizes []Size, maxPixels int) (Size, error) {
	if len(sizes) == 0 {
		return Size{}, fmt.Errorf("no sizes available")
	}

	var best Size
	found := false
	for _, s := range sizes {
		if s.Width <= maxPixels && s.Height <= maxPixels {
			if !found || s.Width > best.Width {
				best = s
				found = true
			}
		}
	}
	if found {
		return best, nil
	}

	return sizes[0], nil
}

func abs(x int) int {
	if x < 0 {
		return -x
	}
	return x
}
