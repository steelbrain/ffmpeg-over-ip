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

// opensValueOnServer reports whether arg is an option whose value is opened
// with plain fopen on the server's disk instead of as an ffmpeg URL. There
// "file:C:/x" would name a file in a directory called "file:C:", while
// `C:\x` is a valid file name in the server's working directory.
//
// -passlogfile is only opened that way by libx264, libx265 and libvvenc. For
// other encoders ffmpeg opens it through the tunnel, and adds the "file:"
// itself (patches/005-passlog.patch).
func opensValueOnServer(arg string) bool {
	name, _, _ := strings.Cut(arg, ":") // drop a stream specifier
	switch name {
	case "-passlogfile", "-vstats_file", "-x265-stats":
		return true
	}
	return false
}

// hlsInitFilenameOption reports whether arg is the HLS muxer option for the
// fMP4 init segment's filename. The muxer joins that filename with the
// playlist's directory, so it must stay relative; otherwise the full path is
// nested inside its own directory.
func hlsInitFilenameOption(arg string) bool {
	name, _, _ := strings.Cut(arg, ":")
	return name == "-hls_fmp4_init_filename"
}

// windowsBaseName returns the last path component of arg, splitting on both
// Windows and URL separators. Any "%v" or "%d" pattern in the file name stays
// for the muxer to expand.
func windowsBaseName(arg string) string {
	if i := strings.LastIndexAny(arg, `\/`); i >= 0 {
		return arg[i+1:]
	}
	return arg
}

// isFileURLDrivePath reports whether arg is "file:" followed by a Windows
// drive path, as Jellyfin sends for HLS outputs.
func isFileURLDrivePath(arg string) bool {
	path, ok := strings.CutPrefix(arg, "file:")
	return ok && isWindowsDrivePath(path)
}

// addFileProtocolToDrivePaths prefixes absolute Windows paths with "file:"
// and converts their backslashes to forward slashes. It is for servers that
// don't run Windows: ffmpeg there parses the drive letter of a Windows
// client's `C:\...` as a URL protocol and fails with "Protocol not found".
//
// With the prefix, ffmpeg opens the path through the tunnel, and the Windows
// client accepts forward slashes. The HLS muxer needs them: outside Windows
// it only splits paths at "/", so with backslashes it would write the full
// path of each segment into the playlist instead of its name. Its
// -hls_fmp4_init_filename is a filename relative to the playlist, though, so
// a drive path there (with or without its "file:" prefix) becomes only its
// base name.
//
// args is not modified.
func addFileProtocolToDrivePaths(args []string) []string {
	out := append([]string(nil), args...)
	for i, arg := range args {
		if i > 0 && hlsInitFilenameOption(args[i-1]) &&
			(isWindowsDrivePath(arg) || isFileURLDrivePath(arg)) {
			if base := windowsBaseName(arg); base != "" {
				out[i] = base
				continue
			}
		}
		if !isWindowsDrivePath(arg) || (i > 0 && opensValueOnServer(args[i-1])) {
			continue
		}
		out[i] = "file:" + strings.ReplaceAll(arg, `\`, "/")
	}
	return out
}
