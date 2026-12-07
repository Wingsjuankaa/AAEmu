# Official Go release verified against go.dev/dl on 2026-12-05.
ARG GO_IMAGE=golang:1.27.4-alpine@sha256:70bd7ddea8b6cbe5d6943cde279d6b67feb10cc924fb9100d1d8757c1575b280
FROM ${GO_IMAGE} AS build
ENV GOTOOLCHAIN=local CGO_ENABLED=0 GOMAXPROCS=2
WORKDIR /src
COPY go.mod ./
COPY internal ./internal
COPY cmd ./cmd
# Reuse only this module's compiler cache instead of retaining a complete new
# cache in every source-change layer. The cache never enters a runtime image.
RUN --mount=type=cache,id=aaemu10-zonego-gobuild,target=/root/.cache/go-build,sharing=locked go test ./... && go build -trimpath -ldflags="-s -w" -o /out/zoneworker ./cmd/zoneworker && go build -trimpath -ldflags="-s -w" -o /out/zonepack ./cmd/zonepack && go build -trimpath -ldflags="-s -w" -o /out/zonegeometry ./cmd/zonegeometry && go build -trimpath -ldflags="-s -w" -o /out/zoneterrain ./cmd/zoneterrain
RUN --mount=type=cache,id=aaemu10-zonego-gobuild,target=/root/.cache/go-build,sharing=locked go build -trimpath -ldflags="-s -w" -o /out/zonenavigation ./cmd/zonenavigation
RUN --mount=type=cache,id=aaemu10-zonego-gobuild,target=/root/.cache/go-build,sharing=locked go build -trimpath -ldflags="-s -w" -o /out/zonepopulation ./cmd/zonepopulation
RUN --mount=type=cache,id=aaemu10-zonego-gobuild,target=/root/.cache/go-build,sharing=locked go build -trimpath -ldflags="-s -w" -o /out/zonecontrol ./cmd/zonecontrol
RUN --mount=type=cache,id=aaemu10-zonego-gobuild,target=/root/.cache/go-build,sharing=locked go build -trimpath -ldflags="-s -w" -o /out/zoneareas ./cmd/zoneareas
RUN --mount=type=cache,id=aaemu10-zonego-gobuild,target=/root/.cache/go-build,sharing=locked go build -trimpath -ldflags="-s -w" -o /out/zonecgf ./cmd/zonecgf && go build -trimpath -ldflags="-s -w" -o /out/zonephysical ./cmd/zonephysical
RUN --mount=type=cache,id=aaemu10-zonego-gobuild,target=/root/.cache/go-build,sharing=locked go build -trimpath -ldflags="-s -w" -o /out/zonecell ./cmd/zonecell
RUN --mount=type=cache,id=aaemu10-zonego-gobuild,target=/root/.cache/go-build,sharing=locked go build -trimpath -ldflags="-s -w" -o /out/zonecgfbinding ./cmd/zonecgfbinding
RUN --mount=type=cache,id=aaemu10-zonego-gobuild,target=/root/.cache/go-build,sharing=locked go build -trimpath -ldflags="-s -w" -o /out/zoneplacements ./cmd/zoneplacements
RUN --mount=type=cache,id=aaemu10-zonego-gobuild,target=/root/.cache/go-build,sharing=locked go build -trimpath -ldflags="-s -w" -o /out/zonephysicalpack ./cmd/zonephysicalpack
RUN --mount=type=cache,id=aaemu10-zonego-gobuild,target=/root/.cache/go-build,sharing=locked go build -trimpath -ldflags="-s -w" -o /out/zonenativeterrain ./cmd/zonenativeterrain
RUN --mount=type=cache,id=aaemu10-zonego-gobuild,target=/root/.cache/go-build,sharing=locked go build -trimpath -ldflags="-s -w" -o /out/zonephysicalscene ./cmd/zonephysicalscene

FROM scratch AS physical-scene-inspector
COPY --from=build /out/zonephysicalscene /zonephysicalscene
USER 65532:65532
ENTRYPOINT ["/zonephysicalscene"]

FROM scratch AS native-terrain-inspector
COPY --from=build /out/zonenativeterrain /zonenativeterrain
USER 65532:65532
ENTRYPOINT ["/zonenativeterrain"]

FROM scratch AS physical-catalog
COPY --from=build /out/zonephysicalpack /zonephysicalpack
USER 65532:65532
ENTRYPOINT ["/zonephysicalpack"]

FROM scratch AS placement-inspector
COPY --from=build /out/zoneplacements /zoneplacements
USER 65532:65532
ENTRYPOINT ["/zoneplacements"]

FROM scratch AS cgf-binding-inspector
COPY --from=build /out/zonecgfbinding /zonecgfbinding
USER 65532:65532
ENTRYPOINT ["/zonecgfbinding"]

FROM scratch AS cell-inspector
COPY --from=build /out/zonecell /zonecell
USER 65532:65532
ENTRYPOINT ["/zonecell"]

FROM scratch AS cgf-inspector
COPY --from=build /out/zonecgf /zonecgf
USER 65532:65532
ENTRYPOINT ["/zonecgf"]

FROM scratch AS physical-inspector
COPY --from=build /out/zonephysical /zonephysical
USER 65532:65532
ENTRYPOINT ["/zonephysical"]

FROM scratch AS areas-inspector
COPY --from=build /out/zoneareas /zoneareas
USER 65532:65532
ENTRYPOINT ["/zoneareas"]

FROM scratch AS control-inspector
COPY --from=build /out/zonecontrol /zonecontrol
USER 65532:65532
ENTRYPOINT ["/zonecontrol"]

FROM scratch AS population-inspector
COPY --from=build /out/zonepopulation /zonepopulation
USER 65532:65532
ENTRYPOINT ["/zonepopulation"]

FROM scratch AS navigation-inspector
COPY --from=build /out/zonenavigation /zonenavigation
USER 65532:65532
ENTRYPOINT ["/zonenavigation"]

FROM scratch AS terrain-inspector
COPY --from=build /out/zoneterrain /zoneterrain
USER 65532:65532
ENTRYPOINT ["/zoneterrain"]

FROM scratch AS geometry-inspector
COPY --from=build /out/zonegeometry /zonegeometry
USER 65532:65532
ENTRYPOINT ["/zonegeometry"]

FROM scratch AS catalog-inspector
COPY --from=build /out/zonepack /zonepack
USER 65532:65532
ENTRYPOINT ["/zonepack"]

FROM scratch AS worker
COPY --from=build /out/zoneworker /zoneworker
USER 65532:65532
ENTRYPOINT ["/zoneworker"]
