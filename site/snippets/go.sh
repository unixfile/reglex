go install github.com/unixfile/reglex@latest
go mod init example.com/tea
reglex go lexers json
go mod tidy
go run .
