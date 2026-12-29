# Changelog

## 0.1.0 (2026-12-29)


### Features

* **internal/engine:** in-place update and delete ([d1f7361](https://github.com/SECOTRON/terraform-provider-httpclient/commit/d1f73619a29a1d34cebda929f25c99b93b7bb26b))
* **internal/engine:** read and create with explicit outcomes ([85713e2](https://github.com/SECOTRON/terraform-provider-httpclient/commit/85713e24b67c55c3d0d0e4d3f1eb2229b06d6c69))
* **internal/expr:** JMESPath evaluation and captured tokens ([3f31401](https://github.com/SECOTRON/terraform-provider-httpclient/commit/3f314011af907b3322646a5008bbd4de0778749d))
* **internal/httpx:** client with authentication and TLS ([9ac0d4d](https://github.com/SECOTRON/terraform-provider-httpclient/commit/9ac0d4da0fd095579f3f35b7fb37526b66626b3f))
* **internal/httpx:** more body formats, Digest, SigV4 and explicit proxy ([bc6801a](https://github.com/SECOTRON/terraform-provider-httpclient/commit/bc6801a92a4e9444544aa0b3dd5e84052b052008))
* **internal/httpx:** safe retries, attempt logs and redaction ([37a511e](https://github.com/SECOTRON/terraform-provider-httpclient/commit/37a511ec24a07989d8290a803421f0983f3a7dab))
* **internal/object:** compare managed fields with API objects ([7b47a3d](https://github.com/SECOTRON/terraform-provider-httpclient/commit/7b47a3dac764aef4c24e5a11b8daca9fe307fdfa))
* **internal/tfjson:** lossless dynamic value conversion ([54b3900](https://github.com/SECOTRON/terraform-provider-httpclient/commit/54b39000a5404ae79c65e256bdb3a2e066183087))
* **provider/object:** provider settings and httpclient_object resource ([9983528](https://github.com/SECOTRON/terraform-provider-httpclient/commit/9983528b843ffa8e7d65bfb59160530b8526b10f))
* **provider/object:** write-only secrets and import ([b76ad25](https://github.com/SECOTRON/terraform-provider-httpclient/commit/b76ad25551a87d4d0c257dd7e2b319e589fef93e))
* **provider/request:** data source and ephemeral request ([f1cdedb](https://github.com/SECOTRON/terraform-provider-httpclient/commit/f1cdedbe718b69178eae9ead4f14d68b97a1a42e))
* **provider/request:** one-off requests and action ([246c838](https://github.com/SECOTRON/terraform-provider-httpclient/commit/246c838f8b7bcd2b634d6be782be07f85f180086))


### Bug Fixes

* **internal/engine:** a failed delete is no longer taken for a missing object ([0d7911d](https://github.com/SECOTRON/terraform-provider-httpclient/commit/0d7911d862fe64c55cb8ffacf4611f5cde239aa2))
* **internal/engine:** never mistake refused deletes, login pages or secrets ([5e319d9](https://github.com/SECOTRON/terraform-provider-httpclient/commit/5e319d98d7608c5a7b17fac0c333e97ca3950dd5))


### Refactoring

* **repo:** rename the provider to httpclient ([c1234ec](https://github.com/SECOTRON/terraform-provider-httpclient/commit/c1234eccb3c24638fda486648ce1b326f174d487))


### Miscellaneous

* **repo:** start the repository ([2bd2b60](https://github.com/SECOTRON/terraform-provider-httpclient/commit/2bd2b60776f920bf09f8e1c50fffb95093520885))
