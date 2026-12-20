package audiotag

import (
	"strconv"
	"strings"
)

// readID3v1 decodes the 128-byte ID3v1/v1.1 tag b found at off (AT-1).
func readID3v1(b []byte, off int64) *Tag {
	t := &Tag{Kind: ID3v1, Offset: off, Size: 128, Meta: &Metadata{}}
	m := t.Meta
	text := func(b []byte) string { return strings.TrimSpace(decodeCP1252(trimNul(b))) }
	add := func(name, v string) {
		if v != "" {
			m.add(name, v)
		}
	}
	add(FieldTitle, text(b[3:33]))
	add(FieldArtist, text(b[33:63]))
	add(FieldAlbum, text(b[63:93]))
	add(FieldDate, text(b[93:97]))
	comment := b[97:127]
	if comment[28] == 0 && comment[29] != 0 {
		t.Version = 1
		add(FieldTrack, strconv.Itoa(int(comment[29])))
		comment = comment[:28]
	}
	add(FieldComment, text(comment))
	if g := b[127]; int(g) < len(genres) {
		add(FieldGenre, genres[g])
	}
	return t
}

// encodeID3v1 writes an ID3v1.1 tag from m; values are truncated to the
// fields' sizes (ED-4).
func encodeID3v1(m *Metadata) []byte {
	b := make([]byte, 128)
	copy(b, "TAG")
	put := func(dst []byte, s string) { copy(dst, encodeCP1252(s)) }
	put(b[3:33], m.First(FieldTitle))
	put(b[33:63], m.First(FieldArtist))
	put(b[63:93], m.First(FieldAlbum))
	put(b[93:97], m.First(FieldDate))
	put(b[97:125], m.First(FieldComment))
	if n, err := strconv.Atoi(strings.TrimSpace(m.First(FieldTrack))); err == nil && n > 0 && n < 256 {
		b[126] = byte(n)
	}
	b[127] = 255
	if g := m.First(FieldGenre); g != "" {
		b[127] = genreIndex(g)
	}
	return b
}

// genres are the ID3v1 genres with Winamp's extensions (0 to 191).
var genres = []string{
	"Blues", "Classic Rock", "Country", "Dance", "Disco", "Funk", "Grunge", "Hip-Hop",
	"Jazz", "Metal", "New Age", "Oldies", "Other", "Pop", "R&B", "Rap",
	"Reggae", "Rock", "Techno", "Industrial", "Alternative", "Ska", "Death Metal", "Pranks",
	"Soundtrack", "Euro-Techno", "Ambient", "Trip-Hop", "Vocal", "Jazz+Funk", "Fusion", "Trance",
	"Classical", "Instrumental", "Acid", "House", "Game", "Sound Clip", "Gospel", "Noise",
	"AlternRock", "Bass", "Soul", "Punk", "Space", "Meditative", "Instrumental Pop", "Instrumental Rock",
	"Ethnic", "Gothic", "Darkwave", "Techno-Industrial", "Electronic", "Pop-Folk", "Eurodance", "Dream",
	"Southern Rock", "Comedy", "Cult", "Gangsta", "Top 40", "Christian Rap", "Pop/Funk", "Jungle",
	"Native American", "Cabaret", "New Wave", "Psychadelic", "Rave", "Showtunes", "Trailer", "Lo-Fi",
	"Tribal", "Acid Punk", "Acid Jazz", "Polka", "Retro", "Musical", "Rock & Roll", "Hard Rock",
	"Folk", "Folk-Rock", "National Folk", "Swing", "Fast Fusion", "Bebob", "Latin", "Revival",
	"Celtic", "Bluegrass", "Avantgarde", "Gothic Rock", "Progressive Rock", "Psychedelic Rock", "Symphonic Rock", "Slow Rock",
	"Big Band", "Chorus", "Easy Listening", "Acoustic", "Humour", "Speech", "Chanson", "Opera",
	"Chamber Music", "Sonata", "Symphony", "Booty Bass", "Primus", "Porn Groove", "Satire", "Slow Jam",
	"Club", "Tango", "Samba", "Folklore", "Ballad", "Power Ballad", "Rhythmic Soul", "Freestyle",
	"Duet", "Punk Rock", "Drum Solo", "A capella", "Euro-House", "Dance Hall", "Goa", "Drum & Bass",
	"Club-House", "Hardcore", "Terror", "Indie", "BritPop", "Negerpunk", "Polsk Punk", "Beat",
	"Christian Gangsta Rap", "Heavy Metal", "Black Metal", "Crossover", "Contemporary Christian", "Christian Rock", "Merengue", "Salsa",
	"Thrash Metal", "Anime", "JPop", "Synthpop", "Abstract", "Art Rock", "Baroque", "Bhangra",
	"Big Beat", "Breakbeat", "Chillout", "Downtempo", "Dub", "EBM", "Eclectic", "Electro",
	"Electroclash", "Emo", "Experimental", "Garage", "Global", "IDM", "Illbient", "Industro-Goth",
	"Jam Band", "Krautrock", "Leftfield", "Lounge", "Math Rock", "New Romantic", "Nu-Breakz", "Post-Punk",
	"Post-Rock", "Psytrance", "Shoegaze", "Space Rock", "Trop Rock", "World Music", "Neoclassical", "Audiobook",
	"Audio Theatre", "Neue Deutsche Welle", "Podcast", "Indie Rock", "G-Funk", "Dubstep", "Garage Rock", "Psybient",
}
