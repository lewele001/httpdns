.PHONY: build run test clean

build:
	go build -o bin/httpdns main.go

run:
	go run main.go

test:
	go test -v ./...

clean:
	rm -rf bin/

docker-build:
	docker build -t httpdns:latest .

docker-run:
	docker run -p 8080:8080 httpdns:latest
