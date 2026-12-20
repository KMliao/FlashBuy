FROM golang:1.27-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd cmd
COPY internal internal
RUN CGO_ENABLED=0 go build -tags timetzdata -trimpath -o /server ./cmd/server

FROM alpine:3.22
COPY --from=build /server /server
USER 65532:65532
EXPOSE 8090
ENTRYPOINT ["/server"]
