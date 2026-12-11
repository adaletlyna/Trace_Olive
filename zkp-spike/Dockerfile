FROM golang:1.26.12
ENV GOTOOLCHAIN=local
ARG CC_SERVER_PORT=9999
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -o /usr/local/bin/zkp-verifier .
EXPOSE 9999
CMD ["zkp-verifier"]
