package server

// file is any file as the page gets it, for decoding answers.
type file struct {
	Handle, Name, Folder, Kind, Error, Format, Gain, Peak string

	Size, Created, Modified int64
	Pages, Width, Height    int
	Sizes                   [][2]int
	Protected, Signed       bool
	Dir, Inner              bool
	Tags, Warnings          []string
}
