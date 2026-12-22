# Copyright (c) 2026 Zededa, Inc.
# SPDX-License-Identifier: Apache-2.0

# The SBOM helpers that package Dockerfiles run while they build, so that syft
# finds what EVE builds from source:
#   register-sbom-pkg.sh  records a source-built package in an apk DB
#   merge-sbom-db.sh      merges several of those DBs into one
#
# A package takes the script it calls from this image:
#   ARG LFEDGE_EVE_SBOM_TOOLS_AUTO_TAG
#   FROM lfedge/eve-sbom-tools:${LFEDGE_EVE_SBOM_TOOLS_AUTO_TAG} AS sbom-tools
#   ...
#   COPY --from=sbom-tools /bin/register-sbom-pkg.sh /bin/
FROM scratch
COPY register-sbom-pkg.sh merge-sbom-db.sh /bin/

ENTRYPOINT []
CMD []
