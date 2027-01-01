FROM scratch
COPY resize /resize
USER 65532:65532
ENTRYPOINT ["/resize"]
