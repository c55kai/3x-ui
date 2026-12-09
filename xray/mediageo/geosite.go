// Package mediageo identifies the single-tag GeoSite libraries bundled with 3X-UI.
package mediageo

import (
	"bytes"
	"fmt"

	"github.com/xtls/xray-core/app/router"
	"google.golang.org/protobuf/encoding/protowire"
	"google.golang.org/protobuf/proto"
)

const (
	Streaming         = "geosite_streaming.dat"
	Social            = "geosite_social.dat"
	Location          = "geosite_location.dat"
	LegacyLocationTag = "IP-LOCATION"
)

var ownerMarker = protowire.AppendString(
	protowire.AppendTag(nil, 50000, protowire.BytesType), "lgdglgc/3x-ui media geosite")

func Tag(file string) string {
	switch file {
	case Streaming:
		return "STREAMING"
	case Social:
		return "SOCIAL"
	case Location:
		return "DEVICE-LOCATION"
	default:
		return ""
	}
}

func IsMedia(file string) bool {
	return file == Streaming || file == Social
}

func Encode(file string, domains []*router.Domain) ([]byte, error) {
	tag := Tag(file)
	if tag == "" || len(domains) == 0 {
		return nil, fmt.Errorf("unknown or empty bundled GeoSite %q", file)
	}
	list := &router.GeoSiteList{Entry: []*router.GeoSite{{CountryCode: tag, Domain: domains}}}
	// The owner is stored in the same file as the data. Xray and other
	// protobuf readers ignore the unknown field.
	list.ProtoReflect().SetUnknown(ownerMarker)
	return proto.MarshalOptions{Deterministic: true}.Marshal(list)
}

func IsManaged(file string, data []byte) bool {
	var list router.GeoSiteList
	if Tag(file) == "" || proto.Unmarshal(data, &list) != nil ||
		!bytes.Equal(list.ProtoReflect().GetUnknown(), ownerMarker) ||
		len(list.Entry) != 1 || len(list.Entry[0].Domain) == 0 {
		return false
	}
	tag := list.Entry[0].CountryCode
	return tag == Tag(file) || (file == Location && tag == LegacyLocationTag)
}
