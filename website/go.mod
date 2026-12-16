// Module boundary preventing the static website/blog media assets (~169 MB)
// from being bundled into the root github.com/ZhangShenao/harness9/v2 Go
// module zip downloaded by `go get`.
module github.com/ZhangShenao/harness9/website

go 1.25.3
