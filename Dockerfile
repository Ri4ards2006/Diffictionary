FROM golang:1.26 AS build
WORKDIR /src
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/diffictionary ./cmd/diffictionary && mkdir /out/data

FROM gcr.io/distroless/static:nonroot
COPY --from=build /out/diffictionary /diffictionary
COPY --from=build --chown=nonroot:nonroot /out/data /data
ENV DIFFICTIONARY_STORE=/data/diffictionary.db
VOLUME /data
EXPOSE 8080
ENTRYPOINT ["/diffictionary"]
