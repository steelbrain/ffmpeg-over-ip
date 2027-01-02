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

// cutDrivePath returns the Windows drive path in arg with forward slashes. arg
// is either the path itself or a "file:" URL of one.
func cutDrivePath(arg string) (path string, ok bool) {
	path = strings.TrimPrefix(arg, "file:")
	return strings.ReplaceAll(path, `\`, "/"), isWindowsDrivePath(path)
}

// drivePathToFileURL turns a Windows drive path into the "file:" URL that
// ffmpeg gets for it.
func drivePathToFileURL(path string) string {
	return "file:" + strings.ReplaceAll(path, `\`, "/")
}

// hlsPlaylist returns the first HLS playlist in args, the arguments after an
// HLS option. Options come before the output they are for, so that is the
// playlist the option belongs to. A drive path is returned the way ffmpeg will
// get it. The result is "" if no argument looks like a playlist.
func hlsPlaylist(args []string) string {
	for i, arg := range args {
		if i > 0 && args[i-1] == "-master_pl_name" {
			continue
		}
		if strings.HasSuffix(strings.ToLower(arg), ".m3u8") {
			if isWindowsDrivePath(arg) {
				return drivePathToFileURL(arg)
			}
			return arg
		}
	}
	return ""
}

// hlsInitFilename returns the value to pass for -hls_fmp4_init_filename when
// the client's value is a Windows drive path, with or without "file:". rest is
// the arguments after the value.
//
// The HLS muxer appends the value to the playlist's directory, so a full path
// would be nested inside that directory. The result is relative to it instead:
// the rest of the path if the file belongs below that directory, otherwise only
// the file name. "%v" and other patterns stay for the muxer to expand.
//
// ok is false if value needs no such change. That includes playlists without a
// "/", like `file:C:\x\out.m3u8` or `x\out.m3u8`: the muxer sees no directory in
// those and opens the value as it is, so only a full path ends up in the right
// place.
func hlsInitFilename(value string, rest []string) (name string, ok bool) {
	path, ok := cutDrivePath(value)
	if !ok {
		return "", false
	}
	name = path[strings.LastIndex(path, "/")+1:]
	if name == "" {
		return "", false
	}

	playlist := hlsPlaylist(rest)
	if playlist == "" {
		return name, true
	}
	dir := playlist[:strings.LastIndex(playlist, "/")+1]
	if dir == "" {
		return "", false
	}
	dir = strings.TrimPrefix(dir, "file:")
	// Windows paths are case-insensitive
	if len(path) > len(dir) && strings.EqualFold(path[:len(dir)], dir) {
		name = path[len(dir):]
	}
	return name, true
}

// hlsMasterName is hlsInitFilename for -master_pl_name. The muxer appends that
// value to the playlist's directory too, or to the one above if the directory
// has "%v" in its name.
//
// The result is only the file name, even if the client asked for another
// directory: the muxer can't refer to the playlists from a master playlist
// elsewhere and would leave it empty.
//
// For a playlist without a "/" the muxer opens the value as it is, and finds
// the playlist only if both paths are written the same way. So next to a
// `file:C:\x\out.m3u8` the master playlist's path gets backslashes as well.
func hlsMasterName(value string, rest []string) (name string, ok bool) {
	path, ok := cutDrivePath(value)
	if !ok {
		return "", false
	}
	name = path[strings.LastIndex(path, "/")+1:]
	if name == "" {
		return "", false
	}

	playlist := hlsPlaylist(rest)
	if playlist == "" || strings.Contains(playlist, "/") {
		return name, true
	}
	if _, ok := cutDrivePath(playlist); ok {
		return "file:" + strings.ReplaceAll(path, "/", `\`), true
	}
	return "", false
}

// addFileProtocolToDrivePaths prefixes absolute Windows paths with "file:"
// and converts their backslashes to forward slashes. It is for servers that
// don't run Windows: ffmpeg there parses the drive letter of a Windows
// client's `C:\...` as a URL protocol and fails with "Protocol not found".
//
// With the prefix, ffmpeg opens the path through the tunnel, and the Windows
// client accepts forward slashes. The HLS muxer needs them: outside Windows
// it only splits paths at "/", so with backslashes it would write the full
// path of each segment into the playlist instead of its name.
//
// The values of -hls_fmp4_init_filename and -master_pl_name become relative to
// the playlist instead, see hlsInitFilename and hlsMasterName.
//
// args is not modified.
func addFileProtocolToDrivePaths(args []string) []string {
	out := append([]string(nil), args...)
	for i, arg := range args {
		if i > 0 && args[i-1] == "-hls_fmp4_init_filename" {
			if name, ok := hlsInitFilename(arg, args[i+1:]); ok {
				out[i] = name
				continue
			}
		}
		if i > 0 && args[i-1] == "-master_pl_name" {
			if name, ok := hlsMasterName(arg, args[i+1:]); ok {
				out[i] = name
				continue
			}
		}
		if !isWindowsDrivePath(arg) || (i > 0 && opensValueOnServer(args[i-1])) {
			continue
		}
		out[i] = drivePathToFileURL(arg)
	}
	return out
}
