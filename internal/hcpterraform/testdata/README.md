# Fixtures

`cost-estimate.json` was written for these tests. It is not a recording of an HCP Terraform account, and it is not copied from any page: no sample text from HashiCorp's documentation is in it.

Its field names and its shape are the interface that the [cost estimates API reference](https://developer.hashicorp.com/terraform/cloud-docs/api-docs/cost-estimates) documents for `GET /cost-estimates/:id`: a JSON:API document whose resource has the type `cost-estimates` and the attributes `error-message`, `status`, `status-timestamps`, `resources`, `resources-count`, `matched-resources-count`, `unmatched-resources-count`, `prior-monthly-cost`, `proposed-monthly-cost` and `delta-monthly-cost`, with each cost a decimal string. The id, the figures, the timestamps and the resource counts are our own.

- `resources` is an empty object. The reference documents it as low-level detail whose keys or structure may change, and the reader does not read it.
- `data` is an array of one resource, the form the reference shows. JSON:API states a single resource as an object. The reader takes both, and the tests build the object form from this file.
- `delta-monthly-cost` is `proposed-monthly-cost` less `prior-monthly-cost`, and `matched-resources-count` and `unmatched-resources-count` add up to `resources-count`. The reference states neither relation; the fixture holds them so that no test leans on a figure the API might not produce.

The tests build every other document they read from this one, field by field, in the test that reads it.
