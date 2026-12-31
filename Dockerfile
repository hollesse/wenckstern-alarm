FROM golang:1-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /wenckstern-alarm .
# leerer Datenordner, damit benannte Volumes dem Nicht-root-Benutzer gehören
RUN mkdir /data

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /wenckstern-alarm /wenckstern-alarm
COPY --from=build --chown=65532:65532 /data /data
ENV DATA_DIR=/data PORT=8080
EXPOSE 8080
ENTRYPOINT ["/wenckstern-alarm"]
