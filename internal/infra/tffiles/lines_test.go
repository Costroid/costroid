package tffiles

import (
	"encoding/json"
	"strings"
	"testing"
)

// toGP3 are the settings of a volume as an offer states them, and rootToGP3
// those of the root volume of an instance.
var (
	toGP3     = settings("type", `"gp2"`, `"gp3"`, "iops", `null`, `3000`, "throughput", `null`, `250`)
	rootToGP3 = settings("root_block_device[0].volume_type", `"gp2"`, `"gp3"`, "root_block_device[0].iops", `null`, `3000`, "root_block_device[0].throughput", `null`, `250`)
)

func settings(texts ...string) []Setting {
	var all []Setting
	for n := 0; n < len(texts); n += 3 {
		all = append(all, Setting{Path: texts[n], From: json.RawMessage(texts[n+1]), To: json.RawMessage(texts[n+2])})
	}
	return all
}

// applied is the text with the lines in the place of those they are for, as a
// host applies a suggestion.
func applied(text string, lines Lines) string {
	all := strings.Split(text, "\n")
	return strings.Join(append(append(append([]string{}, all[:lines.From-1]...), lines.New...), all[lines.To:]...), "\n")
}

func TestRewrittenGivesTheBlockItsSettings(t *testing.T) {
	for name, at := range map[string]struct {
		text, want string
		settings   []Setting
		kind       string
		from, to   int
	}{
		"a value that is written": {
			text:     "resource \"aws_ebs_volume\" \"data\" {\n  size = 1200\n  type = \"gp2\" # the old one\n}\n",
			want:     "resource \"aws_ebs_volume\" \"data\" {\n  size       = 1200\n  type       = \"gp3\" # the old one\n  iops       = 3000\n  throughput = 250\n}\n",
			settings: toGP3, from: 2, to: 3,
		},
		"a neighbour is aligned already": {
			text:     "resource \"aws_ebs_volume\" \"data\" {\n  availability_zone = \"a\"\n  type              = \"gp2\"\n}\n",
			want:     "resource \"aws_ebs_volume\" \"data\" {\n  availability_zone = \"a\"\n  type              = \"gp3\"\n  iops              = 3000\n  throughput        = 250\n}\n",
			settings: toGP3, from: 3, to: 3,
		},
		"a setting that is not written": {
			text:     "resource \"aws_ebs_volume\" \"data\" {\n  availability_zone = \"a\"\n  tags = {\n    type = \"gp2\"\n  }\n}\n",
			want:     "resource \"aws_ebs_volume\" \"data\" {\n  availability_zone = \"a\"\n  type              = \"gp3\"\n  iops              = 3000\n  throughput        = 250\n  tags = {\n    type = \"gp2\"\n  }\n}\n",
			settings: toGP3, from: 2, to: 2,
		},
		"a file that was not formatted keeps its own way": {
			text:     "resource \"aws_ebs_volume\" \"data\" {\n\tsize=1200\n\ttype=\"gp2\"\n}\n",
			want:     "resource \"aws_ebs_volume\" \"data\" {\n\tsize=1200\n\ttype=\"gp3\"\n\tiops = 3000\n\tthroughput = 250\n}\n",
			settings: toGP3, from: 3, to: 3,
		},
		"a block inside the resource": {
			kind:     "aws_instance",
			text:     "resource \"aws_instance\" \"data\" {\n  ami = \"a\"\n  root_block_device {\n    volume_size = 600\n    volume_type = \"gp2\"\n  }\n  ebs_block_device {\n    volume_type = \"gp2\"\n  }\n}\n",
			want:     "resource \"aws_instance\" \"data\" {\n  ami = \"a\"\n  root_block_device {\n    volume_size = 600\n    volume_type = \"gp3\"\n    iops        = 3000\n    throughput  = 250\n  }\n  ebs_block_device {\n    volume_type = \"gp2\"\n  }\n}\n",
			settings: rootToGP3, from: 5, to: 5,
		},
		"every setting is written": {
			text:     "resource \"aws_ebs_volume\" \"data\" {\n  type       = \"gp2\"\n  throughput = 128\n  iops       = \"100\"\n}\n",
			want:     "resource \"aws_ebs_volume\" \"data\" {\n  type       = \"gp3\"\n  throughput = 250\n  iops       = 3000\n}\n",
			settings: settings("type", `"gp2"`, `"gp3"`, "iops", `100`, `3000`, "throughput", `128`, `250`), from: 2, to: 4,
		},
	} {
		t.Run(name, func(t *testing.T) {
			kind := at.kind
			if kind == "" {
				kind = "aws_ebs_volume"
			}
			lines, err := Rewritten([]byte(at.text), kind, "data", at.settings)
			if err != nil {
				t.Fatal(err)
			}
			if lines.From != at.from || lines.To != at.to {
				t.Errorf("the lines are %d to %d, not %d to %d", lines.From, lines.To, at.from, at.to)
			}
			if got := applied(at.text, lines); got != at.want {
				t.Errorf("the file reads\n%s\nnot\n%s", got, at.want)
			}
		})
	}
}

func TestRewrittenRefusesWhatItCannotTell(t *testing.T) {
	volume := func(arguments string) string {
		return "resource \"aws_ebs_volume\" \"data\" {\n" + arguments + "}\n"
	}
	instance := func(arguments string) string {
		return "resource \"aws_instance\" \"data\" {\n" + arguments + "}\n"
	}
	for name, at := range map[string]struct{ text, why string }{
		"a variable":              {volume("  type = var.kind\n"), "plain value"},
		"a local value":           {volume("  type = local.kind\n"), "plain value"},
		"a condition":             {volume("  type = true ? \"gp2\" : \"io1\"\n"), "plain value"},
		"a template":              {volume("  type = \"gp${2}\"\n"), "plain value"},
		"another value":           {volume("  type = \"st1\"\n"), "plain value"},
		"null":                    {volume("  type = null\n"), "plain value"},
		"iops of a variable":      {volume("  type = \"gp2\"\n  iops = var.iops\n"), "plain value"},
		"lines of Windows":        {strings.ReplaceAll(volume("  type = \"gp2\"\n"), "\n", "\r\n"), "Windows"},
		"no block":                {"resource \"aws_ebs_volume\" \"other\" {\n  type = \"gp2\"\n}\n", "no such block"},
		"two blocks":              {volume("  type = \"gp2\"\n") + volume("  type = \"gp2\"\n"), "twice"},
		"a block on one line":     {"resource \"aws_ebs_volume\" \"data\" { type = \"gp2\" }\n", "cannot be changed"},
		"an empty block":          {volume(""), "no line"},
		"no HCL":                  {"resource {{{", "not HCL"},
		"a fence in its lines":    {volume("  type = \"gp2\" # ```\n"), "cannot stand"},
		"a letter that hides":     {volume("  type = \"gp2\" # \u202eabc\n"), "cannot stand"},
		"a comment over lines":    {volume("  type = \"gp2\" /* a\n b */\n"), "cannot be changed"},
		"a heredoc comes last":    {volume("  user = <<-A\n    a\n  A\n"), "no line"},
		"a dynamic block":         {instance("  dynamic \"root_block_device\" {\n    for_each = [1]\n    content {\n      volume_type = \"gp2\"\n    }\n  }\n"), "dynamic"},
		"no block of the setting": {instance("  ami = \"a\"\n"), "0 times"},
		"two blocks of it":        {instance("  root_block_device {\n    volume_type = \"gp2\"\n  }\n  root_block_device {\n    volume_type = \"gp2\"\n  }\n"), "2 times"},
	} {
		t.Run(name, func(t *testing.T) {
			kind, all := "aws_ebs_volume", toGP3
			if strings.Contains(at.text, "aws_instance") {
				kind, all = "aws_instance", rootToGP3
			}
			lines, err := Rewritten([]byte(at.text), kind, "data", all)
			if err == nil || !strings.Contains(err.Error(), at.why) {
				t.Errorf("it answers %+v and %v, not an error with %q", lines, err, at.why)
			}
		})
	}
}

func TestWrittenFindsTheFileOfABlock(t *testing.T) {
	const volume = "resource \"aws_ebs_volume\" \"data\" {\n  count = 2\n  type  = \"gp2\"\n}\n"
	for name, at := range map[string]struct {
		files map[string]string
		why   string
	}{
		"beside others": {files: map[string]string{
			"network.tf": "resource \"aws_vpc\" \"data\" {\n}\n",
			// Each reads the volume, and none the settings.
			"use.tf": "resource \"aws_volume_attachment\" \"a\" {\n  count      = 2\n  volume_id  = aws_ebs_volume.data[count.index].id\n  depends_on = [aws_ebs_volume.data]\n}\noutput \"ids\" {\n  value = aws_ebs_volume.data[*].id\n}\noutput \"first\" {\n  value = aws_ebs_volume.data[0].arn\n}\noutput \"by_key\" {\n  value = { for key, disk in aws_ebs_volume.data : disk.id => key if disk.arn != null }\n}\noutput \"other\" {\n  value = aws_ebs_volume.other.type\n}\n",
		}},
		"an override file":              {map[string]string{"main_override.tf": ""}, "main_override.tf"},
		"a file of JSON":                {map[string]string{"cdk.tf.json": "{}"}, "cdk.tf.json"},
		"a file of OpenTofu's":          {map[string]string{"more.tofu": ""}, "more.tofu"},
		"a file that is not HCL":        {map[string]string{"broken.tf": "a {{"}, "broken.tf"},
		"the block again":               {map[string]string{"again.tf": volume}, "twice"},
		"an output reads the type":      {map[string]string{"o.tf": "output \"a\" {\n  value = aws_ebs_volume.data[0].type\n}\n"}, "reads"},
		"a splat reads the type":        {map[string]string{"o.tf": "output \"a\" {\n  value = aws_ebs_volume.data[*].type\n}\n"}, "reads"},
		"an index reads the type":       {map[string]string{"o.tf": "resource \"aws_ebs_volume\" \"b\" {\n  count = 2\n  type  = aws_ebs_volume.data[count.index].type\n}\n"}, "reads"},
		"an output holds it whole":      {map[string]string{"o.tf": "output \"a\" {\n  value = aws_ebs_volume.data\n}\n"}, "reads"},
		"a loop reads them all":         {map[string]string{"o.tf": "output \"a\" {\n  value = [for v in aws_ebs_volume.data : v.type]\n}\n"}, "reads"},
		"a loop holds them whole":       {map[string]string{"o.tf": "output \"a\" {\n  value = [for v in aws_ebs_volume.data : v]\n}\n"}, "reads"},
		"a loop looks at the type":      {map[string]string{"o.tf": "output \"a\" {\n  value = [for v in aws_ebs_volume.data : v.id if v.type == \"gp2\"]\n}\n"}, "reads"},
		"a text reads the type in part": {map[string]string{"o.tf": "output \"a\" {\n  value = \"is ${aws_ebs_volume.data[0].type}\"\n}\n"}, "reads"},
	} {
		t.Run(name, func(t *testing.T) {
			at.files["main.tf"] = volume
			file, text, err := Written(write(t, at.files), "aws_ebs_volume", "data", toGP3)
			if at.why == "" && (err != nil || file != "main.tf" || string(text) != volume) {
				t.Errorf("it answers %q and %v", file, err)
			}
			if at.why != "" && (err == nil || !strings.Contains(err.Error(), at.why)) {
				t.Errorf("it answers %q and %v, not an error with %q", file, err, at.why)
			}
		})
	}
	for name, text := range map[string]string{
		"a program writes it": "# Generated by Terragrunt. Sig: nIlQXj57tbuaRZEa\n" + volume,
		"it is not to edit":   "\n// Code from a tool. DO NOT EDIT.\n" + volume,
		"it ignores the type": strings.Replace(volume, "}", "  lifecycle {\n    ignore_changes = [tags, type]\n  }\n}", 1),
		"it ignores all":      strings.Replace(volume, "}", "  lifecycle {\n    ignore_changes = all\n  }\n}", 1),
		"it is not there":     "",
	} {
		t.Run(name, func(t *testing.T) {
			if file, _, err := Written(write(t, map[string]string{"main.tf": text}), "aws_ebs_volume", "data", toGP3); err == nil {
				t.Errorf("it answers %q", file)
			}
		})
	}
	ignoresTags := strings.Replace(volume, "}", "  lifecycle {\n    ignore_changes = [tags]\n  }\n}", 1)
	if _, _, err := Written(write(t, map[string]string{"main.tf": "# How the disks generated last year grow.\n" + ignoresTags}), "aws_ebs_volume", "data", toGP3); err != nil {
		t.Errorf("a block that ignores its tags is refused: %v", err)
	}
}
