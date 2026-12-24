package main

import (
	"path/filepath"
	"strings"
	"testing"
)

// TestInitListsTheStacksOfAStage reads apps whose stacks stand in the stages
// their classes make. The first is one whose list the CDK itself was asked for:
// npx cdk list names the same eight.
func TestInitListsTheStacksOfAStage(t *testing.T) {
	const stage = `import { Stage, StageProps } from 'aws-cdk-lib';
export class AppStage extends Stage {
  constructor(scope: Construct, id: string, props?: StageProps) {
    super(scope, id, props);
    const data = new DataStack(this, 'Data', {});
    new ApiStack(this, 'Api', {
      table: data.table,
    });
  }
}
`
	for name, c := range map[string]struct {
		files map[string]string
		want  string
	}{
		"stages, one of them in a pipeline": {map[string]string{
			"bin/app.ts": `const app = new cdk.App();
new ApiStack(app, 'Tools');
new AppStage(app, 'Beta', { env: { region: 'eu-west-1' } });
const dev = new cdk.Stage(app, 'Dev');
new ApiStack(dev, 'Tools');
new PipelineStack(app, 'Pipe');
`,
			"lib/stage.ts": stage,
			"lib/pipeline.ts": `export class PipelineStack extends cdk.Stack {
  constructor(scope: Construct, id: string) {
    super(scope, id);
    const pipeline = new CodePipeline(this, 'Pipeline', {});
    pipeline.addStage(new AppStage(this, 'Prod'));
    new WorkersStack(this, 'Workers');
    new ApiStack(this, 'Inner');
  }
}
export class WorkersStack extends cdk.NestedStack {}
export class ApiStack extends cdk.Stack {}
`,
			"test/app.test.ts": "const app = new cdk.App();\nnew ApiStack(app, 'Test');\n",
		}, "Tools Beta/Data Beta/Api Dev/Tools Pipe Pipe/Prod/Data Pipe/Prod/Api Pipe/Inner"},
		"Python": {map[string]string{
			"app.py": "app = cdk.App()\nShopStage(app, \"Prod\")\nbeta = cdk.Stage(app, \"Beta\")\nApiStack(beta, \"Api\")\n",
			"shop/stage.py": `class ShopStage(cdk.Stage):
    def __init__(self, scope, construct_id, **kwargs):
        super().__init__(scope, construct_id, **kwargs)
        # OldStack(self, "Old")
        self.api = ApiStack(self, "Api")
        DataStack(
            self, "Data")
`,
		}, "Prod/Api Prod/Data Beta/Api"},
		"a stage that extends one of the app's": {map[string]string{
			"app.ts":       "new EuStage(app, 'Eu');\n",
			"lib/stage.ts": stage + "export class EuStage extends AppStage {\n  more() {\n    new LogsStack(this, 'Logs');\n  }\n}\n",
		}, "Eu/Logs Eu/Data Eu/Api"},
		"a stage of an API, and names that the code works out": {map[string]string{
			"app.ts": "const app = new App();\nnew ShopStack(app, 'Shop');\nnew AppStage(app, `App-${name}`);\n",
			"lib/shop.ts": `export class ShopStack extends Stack {
  constructor(scope: Construct, id: string) {
    super(scope, id);
    const live = new apigateway.Stage(this, 'live', { deployment });
  }
}
`,
			"lib/stage.ts": stage,
		}, "Shop"},
		"a class that extends itself": {map[string]string{"app.ts": "class LoopStage extends LoopStage {}\nnew LoopStage(app, 'Loop');\nnew ShopStack(app, 'Shop');\n"}, "Shop"},
	} {
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			for file, text := range c.files {
				writeFile(t, filepath.Join(root, filepath.FromSlash(file)), text)
			}
			if got := strings.Join(readCDK(root).stacks(), " "); got != c.want {
				t.Errorf("the stacks are\n%s\nwant\n%s", got, c.want)
			}
		})
	}
}

// TestAStageHasTheNameItsHostAsksFor writes the stack of a stage as the CDK
// lists it where the workflow has the CDK's step, and as AWS calls it elsewhere.
func TestAStageHasTheNameItsHostAsksFor(t *testing.T) {
	files := map[string]string{"cdk.json": "{}", "package.json": "{}", "app.ts": "const prod = new cdk.Stage(app, 'Prod');\nnew ShopStack(prod, 'Shop');\n"}
	for host, want := range map[string]string{githubHost: "Prod/Shop", gitlabHost: "Prod-Shop", azureHost: "Prod-Shop"} {
		if written, _ := initStack(t, host, files); !strings.Contains(written, " STACK_NAME: "+want+"\n") {
			t.Errorf("%s: the file does not price %s", host, want)
		}
	}
}
