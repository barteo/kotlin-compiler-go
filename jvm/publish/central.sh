#!/usr/bin/env bash
# central.sh uploads what jvm/publish wrote to build/staging, signed, to
# Maven Central through the Central Portal's publisher API, as one
# deployment.
#
#	jvm/publish/central.sh [USER_MANAGED|AUTOMATIC]
#
# USER_MANAGED (the default) leaves the deployment for a person to look at
# and release on central.sonatype.com; AUTOMATIC releases it once it
# validates. MAVEN_CENTRAL_USERNAME and MAVEN_CENTRAL_PASSWORD are a Portal
# user token. The staging repository must hold a release version, every
# file with its .asc (SIGNING_KEY when jvm/publish ran), .md5 and .sha1.
set -euo pipefail

here=$(cd "$(dirname "$0")" && pwd)
staging=$here/build/staging
mode=${1:-USER_MANAGED}
: "${MAVEN_CENTRAL_USERNAME:?}" "${MAVEN_CENTRAL_PASSWORD:?}"

[ -d "$staging" ] || { echo "central.sh: no $staging: run jvm/publish first" >&2; exit 1; }
if find "$staging" -path '*-SNAPSHOT*' -print -quit | grep -q .; then
	echo "central.sh: Maven Central takes no SNAPSHOT versions" >&2
	exit 1
fi
missing=$(find "$staging" -type f \( -name '*.jar' -o -name '*.pom' -o -name '*.module' \) | while read -r f; do
	[ -f "$f.asc" ] || echo "$f"
done)
[ -z "$missing" ] || { echo "central.sh: not signed:" >&2; echo "$missing" >&2; exit 1; }

bundle=$here/build/central-bundle.zip
rm -f "$bundle"
# The bundle is the repository layout, without maven-metadata.xml, which
# Central writes itself.
(cd "$staging" && find . -type f -not -name 'maven-metadata.xml*' | sed 's|^\./||' | LC_ALL=C sort | zip -q -X "$bundle" -@)
version=$(cd "$staging/io/github/barteo/kc/kc-aa" && ls)
token=$(printf '%s:%s' "$MAVEN_CENTRAL_USERNAME" "$MAVEN_CENTRAL_PASSWORD" | base64 | tr -d '\n')
id=$(curl -sSf -X POST -H "Authorization: Bearer $token" \
	--form "bundle=@$bundle" --form-string "name=kc-aa $version" \
	"https://central.sonatype.com/api/v1/publisher/upload?publishingType=$mode")
echo "central.sh: deployment $id ($mode)"
# Wait for validation, which takes minutes.
for _ in $(seq 1 90); do
	state=$(curl -sSf -X POST -H "Authorization: Bearer $token" \
		"https://central.sonatype.com/api/v1/publisher/status?id=$id" | python3 -I -c 'import json,sys; print(json.load(sys.stdin)["deploymentState"])')
	case $state in
	VALIDATED | PUBLISHING | PUBLISHED) echo "central.sh: $state"; exit 0 ;;
	FAILED)
		curl -sS -X POST -H "Authorization: Bearer $token" "https://central.sonatype.com/api/v1/publisher/status?id=$id" >&2
		echo >&2
		exit 1 ;;
	esac
	sleep 20
done
echo "central.sh: deployment $id still $state" >&2
exit 1
