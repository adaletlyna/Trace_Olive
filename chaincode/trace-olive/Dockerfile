FROM golang:1.26.12
ENV GOTOOLCHAIN=local CGO_ENABLED=0
WORKDIR /src
COPY . .
RUN go mod tidy && go build -o /usr/local/bin/traceolive .
ENV CHAINCODE_SERVER_ADDRESS=0.0.0.0:9999
CMD ["traceolive"]
