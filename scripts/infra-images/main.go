// Command infra-images answers EC2's DescribeImages with invented images, so
// a golden plan that reads one with a data source is made with no AWS account
// and no network. The aws provider asks it instead of EC2 where
// AWS_ENDPOINT_URL_EC2 names its address. scripts/infra-goldens.sh starts the
// command and stops it when the plans are written.
//
// It reads one thing of a request, the filter on an image's name, in which *
// stands for any text. Any other request is refused.
package main

import (
	"encoding/xml"
	"flag"
	"log"
	"net/http"
	"path"
)

const nobody = "000000000000"

type image struct {
	ID              string        `xml:"imageId"`
	Location        string        `xml:"imageLocation"`
	State           string        `xml:"imageState"`
	Owner           string        `xml:"imageOwnerId"`
	Created         string        `xml:"creationDate"`
	Public          bool          `xml:"isPublic"`
	Codes           []productCode `xml:"productCodes>item"`
	Architecture    string        `xml:"architecture"`
	Type            string        `xml:"imageType"`
	Platform        string        `xml:"platform,omitempty"`
	PlatformDetails string        `xml:"platformDetails"`
	UsageOperation  string        `xml:"usageOperation"`
	Name            string        `xml:"name"`
	Description     string        `xml:"description"`
	RootType        string        `xml:"rootDeviceType"`
	Root            string        `xml:"rootDeviceName"`
	Volumes         []volume      `xml:"blockDeviceMapping>item"`
	Virtualization  string        `xml:"virtualizationType"`
	Hypervisor      string        `xml:"hypervisor"`
}

type productCode struct {
	Code string `xml:"productCode"`
	Type string `xml:"type"`
}

type volume struct {
	Device     string `xml:"deviceName"`
	Snapshot   string `xml:"ebs>snapshotId"`
	GB         int    `xml:"ebs>volumeSize"`
	Delete     bool   `xml:"ebs>deleteOnTermination"`
	Type       string `xml:"ebs>volumeType"`
	IOPS       int    `xml:"ebs>iops,omitempty"`
	Throughput int    `xml:"ebs>throughput,omitempty"`
	Encrypted  bool   `xml:"ebs>encrypted"`
}

// images are the images the goldens name.
var images = []image{
	{ID: "ami-0000000000000a001", Name: "linux", Root: "/dev/xvda", Volumes: []volume{
		{Device: "/dev/xvda", GB: 8, Type: "gp3", IOPS: 3000, Throughput: 125},
	}},
	{ID: "ami-0000000000000a002", Name: "windows", Root: "/dev/sda1", Platform: "windows", PlatformDetails: "Windows", UsageOperation: "RunInstances:0002", Volumes: []volume{
		{Device: "/dev/sda1", GB: 30, Type: "gp2"},
	}},
	{ID: "ami-0000000000000a003", Name: "database", Root: "/dev/xvda", PlatformDetails: "Linux with SQL Server Standard", UsageOperation: "RunInstances:0004", Volumes: []volume{
		{Device: "/dev/xvda", GB: 40, Type: "gp3", IOPS: 4000, Throughput: 250},
		{Device: "/dev/sdb", GB: 100, Type: "gp3", IOPS: 3000, Throughput: 125},
	}},
	{ID: "ami-0000000000000a004", Name: "sold", Root: "/dev/xvda", Codes: []productCode{{Code: "invented", Type: "marketplace"}}, Volumes: []volume{
		{Device: "/dev/xvda", GB: 20, Type: "gp3", IOPS: 3000, Throughput: 125},
	}},
	{ID: "ami-0000000000000b001", Name: "layers", Root: "/dev/xvda", Volumes: []volume{
		{Device: "/dev/xvda", GB: 8, Type: "gp3", IOPS: 4000, Throughput: 250},
		{Device: "/dev/sdb", GB: 100, Type: "gp3", IOPS: 5000, Throughput: 500},
		{Device: "/dev/sdc", GB: 200, Type: "io2", IOPS: 70000},
		{Device: "/dev/sdd", GB: 500, Type: "st1"},
		{Device: "/dev/sde", GB: 50, Type: "standard"},
		{Device: "/dev/sdf", GB: 10, Type: "io1", IOPS: 500},
	}},
	{ID: "ami-0aaaaaaaaaaaaaaa1", Name: "app-2026-12-20", Owner: "123456789012", Created: "2026-12-20T00:00:00.000Z", Root: "/dev/xvda", Volumes: []volume{
		{Device: "/dev/xvda", GB: 20, Type: "gp3", IOPS: 3000, Throughput: 125},
		{Device: "/dev/sdf", GB: 500, Type: "gp3", IOPS: 6000, Throughput: 250},
		{Device: "/dev/sdg", GB: 200, Type: "st1"},
	}},
}

func main() {
	address := flag.String("listen", "127.0.0.1:8798", "the address to answer on")
	flag.Parse()
	http.HandleFunc("/", answer)
	log.Fatal(http.ListenAndServe(*address, nil))
}

func answer(w http.ResponseWriter, r *http.Request) {
	if r.FormValue("Action") != "DescribeImages" || r.FormValue("Filter.1.Name") != "name" {
		http.Error(w, "infra-images answers DescribeImages with a filter on the name alone", http.StatusBadRequest)
		return
	}
	var found struct {
		XMLName xml.Name `xml:"http://ec2.amazonaws.com/doc/2016-11-15/ DescribeImagesResponse"`
		Request string   `xml:"requestId"`
		Images  []image  `xml:"imagesSet>item"`
	}
	found.Request = "invented"
	for _, i := range images {
		if named, err := path.Match(r.FormValue("Filter.1.Value.1"), i.Name); err == nil && named {
			found.Images = append(found.Images, whole(i))
		}
	}
	w.Header().Set("Content-Type", "text/xml;charset=UTF-8")
	if err := xml.NewEncoder(w).Encode(found); err != nil {
		log.Print(err)
	}
}

// whole is the image with what most of them share.
func whole(i image) image {
	i.Location, i.State, i.Public, i.Architecture = "invented/"+i.Name, "available", true, "x86_64"
	i.Type, i.Description, i.RootType, i.Virtualization, i.Hypervisor = "machine", "invented", "ebs", "hvm", "xen"
	if i.Owner == "" {
		i.Owner = nobody
	}
	if i.Created == "" {
		i.Created = "2026-12-01T00:00:00.000Z"
	}
	if i.UsageOperation == "" {
		i.PlatformDetails, i.UsageOperation = "Linux/UNIX", "RunInstances"
	}
	volumes := make([]volume, len(i.Volumes))
	for n, v := range i.Volumes {
		v.Snapshot, v.Delete = "snap-00000000000000000", true
		volumes[n] = v
	}
	i.Volumes = volumes
	return i
}
