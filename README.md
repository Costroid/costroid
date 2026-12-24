A made repository of two Terraform configurations and a cluster that Flux syncs. It tries the file that `costroid init` writes for both on GitHub's own runners. Nothing here is deployed, and no job holds a credential.

`.trial/action` is Costroid's action at the commit under test. `.github/workflows/costroid.yml` is what `init` wrote, with the changes that the head of the file lists.
