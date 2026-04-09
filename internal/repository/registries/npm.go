package registries

import (
	"fmt"
	"path"
	"github.com/ArefShojaei/Rango/internal/http"
	"github.com/ArefShojaei/Rango/internal/format"
)

type NPM struct {
	Package string
	Version string
}

func (n *NPM) Fetch() (string, string) {
	mirror := "https://package-mirror.liara.ir/repository/npm/"
	url := fmt.Sprintf("%s/%s", mirror, n.Package)

	body, _ := http.SendRequest(url)
		
	data, _ := http.GetJSONContent[format.NPM](body)

	latest := data.DistTags[n.Version]
	
	tarball := data.Versions[latest].Dist.Tarball

	filename := path.Base(tarball)

	return tarball, filename
}