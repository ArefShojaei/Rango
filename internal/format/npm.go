package format

type NPM struct {
	DistTags map[string]string `json:"dist-tags"`
	Versions map[string]Version `json:"versions"`
}

type Version struct {
	Dist Dist `json:"dist"`
}

type Dist struct {
	Tarball string `json:"tarball"`
}