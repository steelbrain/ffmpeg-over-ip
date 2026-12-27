package main

import (
	"reflect"
	"testing"
)

func TestAddFileProtocolToDrivePaths(t *testing.T) {
	tests := []struct {
		name string
		in   []string
		want []string
	}{
		{
			name: "nil",
			in:   nil,
			want: nil,
		},
		{
			name: "no windows paths",
			in:   []string{"-nostdin", "-i", "file:/tmp/in.mkv", "-c:v", "copy", "/tmp/out.mkv"},
			want: []string{"-nostdin", "-i", "file:/tmp/in.mkv", "-c:v", "copy", "/tmp/out.mkv"},
		},
		{
			name: "output path",
			in:   []string{"-i", `file:C:\Users\skyline\movie.mkv`, "-y", `C:\ProgramData\Jellyfin\2.srt`},
			want: []string{"-i", `file:C:\Users\skyline\movie.mkv`, "-y", `file:C:/ProgramData/Jellyfin/2.srt`},
		},
		{
			name: "forward slash and lowercase drive",
			in:   []string{`d:/videos/out.ts`},
			want: []string{`file:d:/videos/out.ts`},
		},
		{
			name: "hls segment pattern with spaces",
			in:   []string{"-hls_segment_filename", `C:\Program Files\Jellyfin\segment %d.ts`, "-y", `C:\Program Files\Jellyfin\playlist.m3u8`},
			want: []string{"-hls_segment_filename", `file:C:/Program Files/Jellyfin/segment %d.ts`, "-y", `file:C:/Program Files/Jellyfin/playlist.m3u8`},
		},
		{
			name: "already prefixed and relative paths stay unchanged",
			in:   []string{`file:C:\Users\skyline\movie.mkv`, `Videos\movie.mkv`, `C:relative.mkv`},
			want: []string{`file:C:\Users\skyline\movie.mkv`, `Videos\movie.mkv`, `C:relative.mkv`},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := addFileProtocolToDrivePaths(tt.in)
			if !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("addFileProtocolToDrivePaths() = %q, want %q", got, tt.want)
			}
		})
	}
}
