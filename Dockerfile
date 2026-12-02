FROM golang:1.26 AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /yabe ./cmd/yabe

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /yabe /yabe
USER 65532:65532
EXPOSE 9180
ENTRYPOINT ["/yabe"]
