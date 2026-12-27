package main

import "strings"

// isWindowsDrivePath reports whether arg is an absolute Windows path with a
// drive letter, like `C:\Videos\movie.mkv`.
func isWindowsDrivePath(arg string) bool {
	if len(arg) < 3 || arg[1] != ':' {
		return false
	}
	c := arg[0]
	if !((c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')) {
		return false
	}
	return arg[2] == '\\' || arg[2] == '/'
}

// addFileProtocolToDrivePaths prefixes absolute Windows paths with "file:"
// and converts their backslashes to forward slashes.
//
// Windows ffmpeg treats `C:\...` as a local path, but the server's ffmpeg on
// Linux parses the drive letter as an unknown URL protocol and fails with
// "Protocol not found". Prefixing "file:" makes the server parse it as a
// file URL and tunnel the path back to the Windows client, which accepts
// forward slashes. Forward slashes also keep the Linux server's HLS muxer
// deriving relative segment names in the playlist instead of embedding the
// full Windows path. Jellyfin prefixes its input paths itself but leaves
// output paths raw.
func addFileProtocolToDrivePaths(args []string) []string {
	var out []string
	for i, arg := range args {
		match := isWindowsDrivePath(arg)
		if !match && out == nil {
			continue
		}
		if out == nil {
			out = make([]string, len(args))
			copy(out, args[:i])
		}
		if match {
			out[i] = "file:" + strings.ReplaceAll(arg, `\`, "/")
		} else {
			out[i] = arg
		}
	}
	if out == nil {
		return args
	}
	return out
}
