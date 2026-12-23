FROM golang:1.27.5 AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
ARG VERSION=dev
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w -X main.version=$VERSION" -o /ahoy ./cmd/ahoy
RUN mkdir /data

FROM scratch
COPY --from=build /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/
COPY --from=build /ahoy /ahoy
COPY --from=build /data /data
ENV AHOY_DATA=/data
VOLUME /data
ENTRYPOINT ["/ahoy"]
CMD ["serve"]
