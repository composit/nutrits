.PHONY: build clean deploy

build:
	@echo "Building Lambda function..."
	GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build -tags lambda.norpc -o bootstrap main.go
	zip ../tf/lambda_function.zip bootstrap

clean:
	rm -f bootstrap ../tf/lambda_function.zip

deploy: build
	cd ../tf && terraform apply -auto-approve

test:
	go test -v ./...

deps:
	go mod download
	go mod tidy