FROM golang:1.26.12
ENV GOTOOLCHAIN=local
ARG CC_SERVER_PORT=9999
WORKDIR /src
COPY . .
RUN go mod tidy && CGO_ENABLED=0 go build -o /usr/local/bin/pdcsmoke .
EXPOSE 9999
CMD ["pdcsmoke"]
