package main

import (
	"reflect"
	"slices"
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
		{
			name: "hls fmp4 init filename becomes relative to playlist",
			in: []string{
				"-hls_fmp4_init_filename", `C:\ProgramData\Jellyfin\cache\hash-1.mp4`,
				"-hls_segment_filename", `C:\ProgramData\Jellyfin\cache\hash%d.mp4`,
				"-y", `C:\ProgramData\Jellyfin\cache\hash.m3u8`,
			},
			want: []string{
				"-hls_fmp4_init_filename", `hash-1.mp4`,
				"-hls_segment_filename", `file:C:/ProgramData/Jellyfin/cache/hash%d.mp4`,
				"-y", `file:C:/ProgramData/Jellyfin/cache/hash.m3u8`,
			},
		},
		{
			name: "hls fmp4 init filename with forward slashes",
			in:   []string{"-hls_fmp4_init_filename", `C:/ProgramData/Jellyfin/cache/init.mp4`},
			want: []string{"-hls_fmp4_init_filename", `init.mp4`},
		},
		{
			name: "already prefixed hls fmp4 init filename becomes relative",
			in: []string{
				"-hls_fmp4_init_filename", `file:C:/ProgramData/Jellyfin/cache/hash-1.mp4`,
				"-hls_segment_filename", `file:C:/ProgramData/Jellyfin/cache/hash%d.mp4`,
				"-y", `file:C:/ProgramData/Jellyfin/cache/hash.m3u8`,
			},
			want: []string{
				"-hls_fmp4_init_filename", `hash-1.mp4`,
				"-hls_segment_filename", `file:C:/ProgramData/Jellyfin/cache/hash%d.mp4`,
				"-y", `file:C:/ProgramData/Jellyfin/cache/hash.m3u8`,
			},
		},
		{
			name: "already prefixed hls fmp4 init filename with backslashes",
			in:   []string{"-hls_fmp4_init_filename", `file:C:\ProgramData\Jellyfin\cache\init.mp4`},
			want: []string{"-hls_fmp4_init_filename", `init.mp4`},
		},
		{
			name: "hls fmp4 init filename below the playlist's directory",
			in:   []string{"-hls_fmp4_init_filename", `c:\HLS\v%v\init.mp4`, "-master_pl_name", "master.m3u8", `C:\hls\out.m3u8`},
			want: []string{"-hls_fmp4_init_filename", `v%v/init.mp4`, "-master_pl_name", "master.m3u8", `file:C:/hls/out.m3u8`},
		},
		{
			name: "hls fmp4 init filename outside the playlist's directory",
			in:   []string{"-hls_fmp4_init_filename", `C:\hls2\init.mp4`, `C:\hls\out.m3u8`},
			want: []string{"-hls_fmp4_init_filename", `init.mp4`, `file:C:/hls/out.m3u8`},
		},
		{
			name: "hls fmp4 init filename for each of two playlists",
			in: []string{
				"-hls_fmp4_init_filename", `C:\a\x\init.mp4`, `C:\a\out.m3u8`,
				"-hls_fmp4_init_filename", `C:\b\y\init.mp4`, `C:\b\out.m3u8`,
			},
			want: []string{
				"-hls_fmp4_init_filename", `x/init.mp4`, `file:C:/a/out.m3u8`,
				"-hls_fmp4_init_filename", `y/init.mp4`, `file:C:/b/out.m3u8`,
			},
		},
		{
			name: "hls fmp4 init filename stays a full path when the muxer sees no playlist directory",
			in: []string{
				"-hls_fmp4_init_filename", `file:C:\hls\init.mp4`, `file:C:\hls\out.m3u8`,
				"-hls_fmp4_init_filename", `C:\hls\init.mp4`, `hls\out.m3u8`,
			},
			want: []string{
				"-hls_fmp4_init_filename", `file:C:\hls\init.mp4`, `file:C:\hls\out.m3u8`,
				"-hls_fmp4_init_filename", `file:C:/hls/init.mp4`, `hls\out.m3u8`,
			},
		},
		{
			name: "relative hls fmp4 init filename stays unchanged",
			in:   []string{"-hls_fmp4_init_filename", `init.mp4`, `C:\hls\out.m3u8`},
			want: []string{"-hls_fmp4_init_filename", `init.mp4`, `file:C:/hls/out.m3u8`},
		},
		{
			name: "hls master playlist name becomes relative",
			in:   []string{"-master_pl_name", `C:\hls\master.m3u8`, "-y", `C:\hls\out.m3u8`},
			want: []string{"-master_pl_name", `master.m3u8`, "-y", `file:C:/hls/out.m3u8`},
		},
		{
			name: "already prefixed hls master playlist name becomes relative",
			in:   []string{"-master_pl_name", `file:C:\hls\master.m3u8`, `file:C:/hls/out.m3u8`},
			want: []string{"-master_pl_name", `master.m3u8`, `file:C:/hls/out.m3u8`},
		},
		{
			name: "hls master playlist name loses other directories",
			in:   []string{"-master_pl_name", `C:\hls\sub\master.m3u8`, `C:\hls\v%v\out.m3u8`},
			want: []string{"-master_pl_name", `master.m3u8`, `file:C:/hls/v%v/out.m3u8`},
		},
		{
			name: "hls master playlist name is written like a playlist with backslashes",
			in:   []string{"-master_pl_name", `C:/hls/master.m3u8`, `file:C:\hls\out.m3u8`},
			want: []string{"-master_pl_name", `file:C:\hls\master.m3u8`, `file:C:\hls\out.m3u8`},
		},
		{
			name: "relative hls master playlist name stays unchanged",
			in:   []string{"-master_pl_name", `master.m3u8`, `C:\hls\out.m3u8`},
			want: []string{"-master_pl_name", `master.m3u8`, `file:C:/hls/out.m3u8`},
		},
		{
			name: "hls init filename and master playlist name together",
			in:   []string{"-hls_fmp4_init_filename", `C:\hls\x\init.mp4`, "-master_pl_name", `C:\hls\master.m3u8`, `C:\hls\out.m3u8`},
			want: []string{"-hls_fmp4_init_filename", `x/init.mp4`, "-master_pl_name", `master.m3u8`, `file:C:/hls/out.m3u8`},
		},
		{
			name: "files opened on the server stay unchanged",
			in:   []string{"-passlogfile:v:0", `C:\tmp\pass`, "-vstats_file", `C:\tmp\vstats`, "-x265-stats", `C:\tmp\x265`, `C:\tmp\out.mp4`},
			want: []string{"-passlogfile:v:0", `C:\tmp\pass`, "-vstats_file", `C:\tmp\vstats`, "-x265-stats", `C:\tmp\x265`, `file:C:/tmp/out.mp4`},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			in := slices.Clone(tt.in)
			got := addFileProtocolToDrivePaths(tt.in)
			if !reflect.DeepEqual(tt.in, in) {
				t.Errorf("input modified: %q, was %q", tt.in, in)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("addFileProtocolToDrivePaths() = %q, want %q", got, tt.want)
			}
		})
	}
}
