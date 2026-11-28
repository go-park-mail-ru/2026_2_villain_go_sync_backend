# Details

Date : 2026-11-29 01:24:05

Directory c:\\Tehnopark\\2026_2_villain_go_sync_backend

Total : 224 files,  24136 codes, 543 comments, 4157 blanks, all 28836 lines

[Summary](results.md) / Details / [Diff Summary](diff.md) / [Diff Details](diff-details.md)

## Files
| filename | language | code | comment | blank | total |
| :--- | :--- | ---: | ---: | ---: | ---: |
| [.dockerignore](/.dockerignore) | Ignore | 15 | 6 | 5 | 26 |
| [Dockerfile](/Dockerfile) | Docker | 11 | 0 | 9 | 20 |
| [Makefile](/Makefile) | Makefile | 44 | 0 | 16 | 60 |
| [README.md](/README.md) | Markdown | 2 | 0 | 1 | 3 |
| [api/proto/auth/v1/auth.proto](/api/proto/auth/v1/auth.proto) | Protocol Buffers | 33 | 0 | 13 | 46 |
| [api/proto/seeker/v1/seeker.proto](/api/proto/seeker/v1/seeker.proto) | Protocol Buffers | 196 | 0 | 50 | 246 |
| [api/proto/vacancy/v1/vacancy.proto](/api/proto/vacancy/v1/vacancy.proto) | Protocol Buffers | 229 | 0 | 54 | 283 |
| [cmd/auth/main.go](/cmd/auth/main.go) | Go | 41 | 1 | 15 | 57 |
| [cmd/seeker/main.go](/cmd/seeker/main.go) | Go | 70 | 0 | 6 | 76 |
| [cmd/server/main.go](/cmd/server/main.go) | Go | 13 | 0 | 6 | 19 |
| [cmd/vacancy/main.go](/cmd/vacancy/main.go) | Go | 73 | 0 | 7 | 80 |
| [db/checks/000015\_vacancies.sql](/db/checks/000015_vacancies.sql) | MS SQL | 62 | 0 | 6 | 68 |
| [db/checks/000017\_integrity.sql](/db/checks/000017_integrity.sql) | MS SQL | 34 | 0 | 5 | 39 |
| [db/checks/000017\_smoke.sql](/db/checks/000017_smoke.sql) | MS SQL | 248 | 0 | 48 | 296 |
| [db/migrations/000001\_create\_app\_user.down.sql](/db/migrations/000001_create_app_user.down.sql) | MS SQL | 1 | 0 | 1 | 2 |
| [db/migrations/000001\_create\_app\_user.up.sql](/db/migrations/000001_create_app_user.up.sql) | MS SQL | 10 | 0 | 1 | 11 |
| [db/migrations/000002\_create\_profiles.down.sql](/db/migrations/000002_create_profiles.down.sql) | MS SQL | 7 | 0 | 3 | 10 |
| [db/migrations/000002\_create\_profiles.up.sql](/db/migrations/000002_create_profiles.up.sql) | MS SQL | 85 | 0 | 12 | 97 |
| [db/migrations/000003\_create\_categories\_and\_vacancies.down.sql](/db/migrations/000003_create_categories_and_vacancies.down.sql) | MS SQL | 4 | 0 | 1 | 5 |
| [db/migrations/000003\_create\_categories\_and\_vacancies.up.sql](/db/migrations/000003_create_categories_and_vacancies.up.sql) | MS SQL | 57 | 0 | 13 | 70 |
| [db/migrations/000004\_create\_resumes.down.sql](/db/migrations/000004_create_resumes.down.sql) | MS SQL | 2 | 0 | 1 | 3 |
| [db/migrations/000004\_create\_resumes.up.sql](/db/migrations/000004_create_resumes.up.sql) | MS SQL | 29 | 0 | 6 | 35 |
| [db/migrations/000005\_create\_applications.down.sql](/db/migrations/000005_create_applications.down.sql) | MS SQL | 2 | 0 | 1 | 3 |
| [db/migrations/000005\_create\_applications.up.sql](/db/migrations/000005_create_applications.up.sql) | MS SQL | 38 | 0 | 6 | 44 |
| [db/migrations/000006\_create\_favorites\_and\_notifications.down.sql](/db/migrations/000006_create_favorites_and_notifications.down.sql) | MS SQL | 3 | 0 | 1 | 4 |
| [db/migrations/000006\_create\_favorites\_and\_notifications.up.sql](/db/migrations/000006_create_favorites_and_notifications.up.sql) | MS SQL | 41 | 0 | 8 | 49 |
| [db/migrations/000007\_create\_documents\_and\_chats.down.sql](/db/migrations/000007_create_documents_and_chats.down.sql) | MS SQL | 5 | 0 | 1 | 6 |
| [db/migrations/000007\_create\_documents\_and\_chats.up.sql](/db/migrations/000007_create_documents_and_chats.up.sql) | MS SQL | 72 | 0 | 10 | 82 |
| [db/migrations/000008\_add\_indexes.down.sql](/db/migrations/000008_add_indexes.down.sql) | MS SQL | 13 | 0 | 1 | 14 |
| [db/migrations/000008\_add\_indexes.up.sql](/db/migrations/000008_add_indexes.up.sql) | MS SQL | 26 | 0 | 13 | 39 |
| [db/migrations/000009\_seed\_initial\_data.down.sql](/db/migrations/000009_seed_initial_data.down.sql) | MS SQL | 6 | 0 | 1 | 7 |
| [db/migrations/000009\_seed\_initial\_data.up.sql](/db/migrations/000009_seed_initial_data.up.sql) | MS SQL | 3 | 0 | 1 | 4 |
| [db/migrations/000010\_add\_profile\_images.down.sql](/db/migrations/000010_add_profile_images.down.sql) | MS SQL | 6 | 0 | 2 | 8 |
| [db/migrations/000010\_add\_profile\_images.up.sql](/db/migrations/000010_add_profile_images.up.sql) | MS SQL | 4 | 0 | 2 | 6 |
| [db/migrations/000011\_add\_vacancy\_currency.down.sql](/db/migrations/000011_add_vacancy_currency.down.sql) | MS SQL | 2 | 0 | 1 | 3 |
| [db/migrations/000011\_add\_vacancy\_currency.up.sql](/db/migrations/000011_add_vacancy_currency.up.sql) | MS SQL | 4 | 0 | 1 | 5 |
| [db/migrations/000012\_cascade\_application\_on\_vacancy\_delete.down.sql](/db/migrations/000012_cascade_application_on_vacancy_delete.down.sql) | MS SQL | 7 | 0 | 2 | 9 |
| [db/migrations/000012\_cascade\_application\_on\_vacancy\_delete.up.sql](/db/migrations/000012_cascade_application_on_vacancy_delete.up.sql) | MS SQL | 8 | 0 | 2 | 10 |
| [db/migrations/000013\_expand\_profiles.down.sql](/db/migrations/000013_expand_profiles.down.sql) | MS SQL | 25 | 0 | 6 | 31 |
| [db/migrations/000013\_expand\_profiles.up.sql](/db/migrations/000013_expand_profiles.up.sql) | MS SQL | 102 | 0 | 11 | 113 |
| [db/migrations/000014\_expand\_resumes.down.sql](/db/migrations/000014_expand_resumes.down.sql) | MS SQL | 30 | 0 | 8 | 38 |
| [db/migrations/000014\_expand\_resumes.up.sql](/db/migrations/000014_expand_resumes.up.sql) | MS SQL | 100 | 0 | 12 | 112 |
| [db/migrations/000015\_expand\_vacancies.down.sql](/db/migrations/000015_expand_vacancies.down.sql) | MS SQL | 22 | 0 | 5 | 27 |
| [db/migrations/000015\_expand\_vacancies.up.sql](/db/migrations/000015_expand_vacancies.up.sql) | MS SQL | 48 | 0 | 7 | 55 |
| [db/migrations/000016\_expand\_applications.down.sql](/db/migrations/000016_expand_applications.down.sql) | MS SQL | 89 | 0 | 16 | 105 |
| [db/migrations/000016\_expand\_applications.up.sql](/db/migrations/000016_expand_applications.up.sql) | MS SQL | 515 | 0 | 76 | 591 |
| [db/migrations/000017\_finalize\_schema.down.sql](/db/migrations/000017_finalize_schema.down.sql) | MS SQL | 29 | 0 | 8 | 37 |
| [db/migrations/000017\_finalize\_schema.up.sql](/db/migrations/000017_finalize_schema.up.sql) | MS SQL | 30 | 0 | 7 | 37 |
| [db/normalized/er\_application.md](/db/normalized/er_application.md) | Markdown | 204 | 0 | 3 | 207 |
| [db/normalized/er\_auth\_seeker.md](/db/normalized/er_auth_seeker.md) | Markdown | 167 | 0 | 3 | 170 |
| [db/normalized/er\_diagram.md](/db/normalized/er_diagram.md) | Markdown | 393 | 0 | 3 | 396 |
| [db/normalized/er\_employer.md](/db/normalized/er_employer.md) | Markdown | 117 | 0 | 3 | 120 |
| [db/normalized/relations.md](/db/normalized/relations.md) | Markdown | 466 | 0 | 356 | 822 |
| [docker-compose.yml](/docker-compose.yml) | YAML | 62 | 1 | 7 | 70 |
| [docs/architecture.md](/docs/architecture.md) | Markdown | 83 | 0 | 32 | 115 |
| [gen/go/auth/v1/auth.pb.go](/gen/go/auth/v1/auth.pb.go) | Go | 378 | 14 | 63 | 455 |
| [gen/go/auth/v1/auth\_grpc.pb.go](/gen/go/auth/v1/auth_grpc.pb.go) | Go | 149 | 29 | 20 | 198 |
| [gen/go/seeker/v1/seeker.pb.go](/gen/go/seeker/v1/seeker.pb.go) | Go | 2,147 | 46 | 330 | 2,523 |
| [gen/go/seeker/v1/seeker\_grpc.pb.go](/gen/go/seeker/v1/seeker_grpc.pb.go) | Go | 435 | 50 | 44 | 529 |
| [gen/go/vacancy/v1/vacancy.pb.go](/gen/go/vacancy/v1/vacancy.pb.go) | Go | 2,491 | 49 | 373 | 2,913 |
| [gen/go/vacancy/v1/vacancy\_grpc.pb.go](/gen/go/vacancy/v1/vacancy_grpc.pb.go) | Go | 507 | 50 | 48 | 605 |
| [go.mod](/go.mod) | Go Module File | 44 | 0 | 5 | 49 |
| [go.sum](/go.sum) | Go Checksum File | 83 | 0 | 1 | 84 |
| [internal/app/config.go](/internal/app/config.go) | Go | 24 | 0 | 5 | 29 |
| [internal/apperrors/errors.go](/internal/apperrors/errors.go) | Go | 22 | 0 | 6 | 28 |
| [internal/config/config.go](/internal/config/config.go) | Go | 87 | 0 | 16 | 103 |
| [internal/config/config\_test.go](/internal/config/config_test.go) | Go | 164 | 0 | 23 | 187 |
| [internal/config/postgres.go](/internal/config/postgres.go) | Go | 46 | 0 | 9 | 55 |
| [internal/config/s3.go](/internal/config/s3.go) | Go | 41 | 0 | 9 | 50 |
| [internal/config/seeker.go](/internal/config/seeker.go) | Go | 32 | 0 | 4 | 36 |
| [internal/config/seeker\_test.go](/internal/config/seeker_test.go) | Go | 36 | 0 | 3 | 39 |
| [internal/config/vacancy.go](/internal/config/vacancy.go) | Go | 32 | 0 | 4 | 36 |
| [internal/delivery/application/handler.go](/internal/delivery/application/handler.go) | Go | 128 | 1 | 21 | 150 |
| [internal/delivery/application/handler\_test.go](/internal/delivery/application/handler_test.go) | Go | 89 | 0 | 22 | 111 |
| [internal/delivery/application/mock\_handler.go](/internal/delivery/application/mock_handler.go) | Go | 59 | 18 | 14 | 91 |
| [internal/delivery/config.go](/internal/delivery/config.go) | Go | 25 | 0 | 4 | 29 |
| [internal/delivery/health/health.go](/internal/delivery/health/health.go) | Go | 10 | 0 | 4 | 14 |
| [internal/delivery/health/health\_test.go](/internal/delivery/health/health_test.go) | Go | 29 | 0 | 6 | 35 |
| [internal/delivery/profile/handler.go](/internal/delivery/profile/handler.go) | Go | 0 | 0 | 1 | 1 |
| [internal/delivery/profile/handler\_test.go](/internal/delivery/profile/handler_test.go) | Go | 276 | 0 | 79 | 355 |
| [internal/delivery/profile/image\_handler\_test.go](/internal/delivery/profile/image_handler_test.go) | Go | 218 | 0 | 34 | 252 |
| [internal/delivery/profile/mock\_handler.go](/internal/delivery/profile/mock_handler.go) | Go | 132 | 32 | 28 | 192 |
| [internal/delivery/profile/request.go](/internal/delivery/profile/request.go) | Go | 25 | 0 | 5 | 30 |
| [internal/delivery/resume/handler.go](/internal/delivery/resume/handler.go) | Go | 142 | 1 | 26 | 169 |
| [internal/delivery/resume/handler\_extra\_test.go](/internal/delivery/resume/handler_extra_test.go) | Go | 144 | 0 | 16 | 160 |
| [internal/delivery/resume/handler\_test.go](/internal/delivery/resume/handler_test.go) | Go | 46 | 0 | 18 | 64 |
| [internal/delivery/resume/mock\_handler.go](/internal/delivery/resume/mock_handler.go) | Go | 78 | 22 | 18 | 118 |
| [internal/delivery/resume/request.go](/internal/delivery/resume/request.go) | Go | 77 | 0 | 7 | 84 |
| [internal/delivery/seeker.go](/internal/delivery/seeker.go) | Go | 264 | 1 | 34 | 299 |
| [internal/dto/application/applicant\_response.go](/internal/dto/application/applicant_response.go) | Go | 61 | 0 | 6 | 67 |
| [internal/dto/application/applicant\_response\_test.go](/internal/dto/application/applicant_response_test.go) | Go | 34 | 0 | 4 | 38 |
| [internal/dto/application/application.go](/internal/dto/application/application.go) | Go | 15 | 0 | 4 | 19 |
| [internal/dto/application/response.go](/internal/dto/application/response.go) | Go | 91 | 0 | 12 | 103 |
| [internal/dto/application/response\_test.go](/internal/dto/application/response_test.go) | Go | 32 | 0 | 4 | 36 |
| [internal/dto/pagination/params.go](/internal/dto/pagination/params.go) | Go | 38 | 0 | 6 | 44 |
| [internal/dto/pagination/response.go](/internal/dto/pagination/response.go) | Go | 44 | 0 | 6 | 50 |
| [internal/dto/profile/profile.go](/internal/dto/profile/profile.go) | Go | 87 | 0 | 9 | 96 |
| [internal/dto/profile/profile\_test.go](/internal/dto/profile/profile_test.go) | Go | 120 | 0 | 8 | 128 |
| [internal/dto/resume/response.go](/internal/dto/resume/response.go) | Go | 53 | 0 | 6 | 59 |
| [internal/dto/resume/response\_test.go](/internal/dto/resume/response_test.go) | Go | 37 | 0 | 4 | 41 |
| [internal/dto/resume/update.go](/internal/dto/resume/update.go) | Go | 6 | 0 | 3 | 9 |
| [internal/dto/structured/request.go](/internal/dto/structured/request.go) | Go | 171 | 0 | 20 | 191 |
| [internal/dto/structured/response.go](/internal/dto/structured/response.go) | Go | 65 | 0 | 11 | 76 |
| [internal/dto/vacancy/response.go](/internal/dto/vacancy/response.go) | Go | 75 | 0 | 7 | 82 |
| [internal/dto/vacancy/response\_test.go](/internal/dto/vacancy/response_test.go) | Go | 61 | 0 | 5 | 66 |
| [internal/dto/vacancy/vacancy.go](/internal/dto/vacancy/vacancy.go) | Go | 44 | 0 | 4 | 48 |
| [internal/gateway/handlers/auth/auth.go](/internal/gateway/handlers/auth/auth.go) | Go | 157 | 0 | 34 | 191 |
| [internal/gateway/handlers/auth/cookies.go](/internal/gateway/handlers/auth/cookies.go) | Go | 30 | 0 | 5 | 35 |
| [internal/gateway/handlers/seeker/request.go](/internal/gateway/handlers/seeker/request.go) | Go | 29 | 0 | 5 | 34 |
| [internal/gateway/handlers/seeker/seeker.go](/internal/gateway/handlers/seeker/seeker.go) | Go | 240 | 9 | 42 | 291 |
| [internal/gateway/handlers/vacancy/handler\_extra\_test.go](/internal/gateway/handlers/vacancy/handler_extra_test.go) | Go | 265 | 0 | 9 | 274 |
| [internal/gateway/handlers/vacancy/handler\_test.go](/internal/gateway/handlers/vacancy/handler_test.go) | Go | 135 | 3 | 17 | 155 |
| [internal/gateway/handlers/vacancy/mock\_handler.go](/internal/gateway/handlers/vacancy/mock_handler.go) | Go | 127 | 30 | 26 | 183 |
| [internal/gateway/handlers/vacancy/request.go](/internal/gateway/handlers/vacancy/request.go) | Go | 41 | 0 | 5 | 46 |
| [internal/gateway/handlers/vacancy/vacancy.go](/internal/gateway/handlers/vacancy/vacancy.go) | Go | 253 | 1 | 43 | 297 |
| [internal/gateway/httputil/errors.go](/internal/gateway/httputil/errors.go) | Go | 26 | 0 | 4 | 30 |
| [internal/gateway/httputil/pagination.go](/internal/gateway/httputil/pagination.go) | Go | 44 | 0 | 5 | 49 |
| [internal/gateway/httputil/response.go](/internal/gateway/httputil/response.go) | Go | 44 | 0 | 9 | 53 |
| [internal/gateway/httputil/response\_test.go](/internal/gateway/httputil/response_test.go) | Go | 91 | 0 | 16 | 107 |
| [internal/gateway/middleware/access\_log.go](/internal/gateway/middleware/access_log.go) | Go | 62 | 0 | 10 | 72 |
| [internal/gateway/middleware/access\_log\_test.go](/internal/gateway/middleware/access_log_test.go) | Go | 137 | 0 | 27 | 164 |
| [internal/gateway/middleware/auth.go](/internal/gateway/middleware/auth.go) | Go | 24 | 0 | 7 | 31 |
| [internal/gateway/middleware/cors.go](/internal/gateway/middleware/cors.go) | Go | 21 | 0 | 5 | 26 |
| [internal/gateway/middleware/cors\_test.go](/internal/gateway/middleware/cors_test.go) | Go | 51 | 0 | 20 | 71 |
| [internal/gateway/middleware/csrf.go](/internal/gateway/middleware/csrf.go) | Go | 38 | 0 | 10 | 48 |
| [internal/gateway/middleware/request\_id.go](/internal/gateway/middleware/request_id.go) | Go | 21 | 0 | 7 | 28 |
| [internal/gateway/middleware/request\_id\_test.go](/internal/gateway/middleware/request_id_test.go) | Go | 69 | 0 | 22 | 91 |
| [internal/gateway/sanitizer/sanitizer.go](/internal/gateway/sanitizer/sanitizer.go) | Go | 28 | 0 | 8 | 36 |
| [internal/gateway/sanitizer/sanitizer\_test.go](/internal/gateway/sanitizer/sanitizer_test.go) | Go | 31 | 0 | 4 | 35 |
| [internal/gateway/security/context.go](/internal/gateway/security/context.go) | Go | 24 | 0 | 9 | 33 |
| [internal/gateway/security/context\_extra\_test.go](/internal/gateway/security/context_extra_test.go) | Go | 80 | 0 | 15 | 95 |
| [internal/gateway/security/csrf.go](/internal/gateway/security/csrf.go) | Go | 12 | 0 | 3 | 15 |
| [internal/gateway/security/token\_verifier.go](/internal/gateway/security/token_verifier.go) | Go | 49 | 0 | 13 | 62 |
| [internal/gateway/server/server.go](/internal/gateway/server/server.go) | Go | 115 | 1 | 23 | 139 |
| [internal/logger/external.go](/internal/logger/external.go) | Go | 27 | 0 | 7 | 34 |
| [internal/repository/application/postgres.go](/internal/repository/application/postgres.go) | Go | 200 | 0 | 28 | 228 |
| [internal/repository/application/postgres\_test.go](/internal/repository/application/postgres_test.go) | Go | 39 | 0 | 10 | 49 |
| [internal/repository/config.go](/internal/repository/config.go) | Go | 30 | 0 | 5 | 35 |
| [internal/repository/domain\_values\_test.go](/internal/repository/domain_values_test.go) | Go | 93 | 0 | 7 | 100 |
| [internal/repository/logging\_pool.go](/internal/repository/logging_pool.go) | Go | 60 | 0 | 15 | 75 |
| [internal/repository/logging\_pool\_test.go](/internal/repository/logging_pool_test.go) | Go | 47 | 0 | 10 | 57 |
| [internal/repository/postgres.go](/internal/repository/postgres.go) | Go | 25 | 0 | 8 | 33 |
| [internal/repository/s3/logging.go](/internal/repository/s3/logging.go) | Go | 31 | 0 | 8 | 39 |
| [internal/repository/s3/s3.go](/internal/repository/s3/s3.go) | Go | 53 | 0 | 8 | 61 |
| [internal/repository/s3/s3\_integration\_test.go](/internal/repository/s3/s3_integration_test.go) | Go | 66 | 1 | 13 | 80 |
| [internal/repository/structured/postgres.go](/internal/repository/structured/postgres.go) | Go | 203 | 0 | 20 | 223 |
| [internal/requestid/request\_id.go](/internal/requestid/request_id.go) | Go | 13 | 0 | 5 | 18 |
| [internal/requestid/request\_id\_test.go](/internal/requestid/request_id_test.go) | Go | 41 | 0 | 7 | 48 |
| [internal/services/auth/delivery/auth\_test.go](/internal/services/auth/delivery/auth_test.go) | Go | 212 | 3 | 38 | 253 |
| [internal/services/auth/delivery/errors.go](/internal/services/auth/delivery/errors.go) | Go | 6 | 0 | 3 | 9 |
| [internal/services/auth/delivery/grpc.go](/internal/services/auth/delivery/grpc.go) | Go | 73 | 0 | 14 | 87 |
| [internal/services/auth/delivery/mock\_handler.go](/internal/services/auth/delivery/mock_handler.go) | Go | 57 | 18 | 14 | 89 |
| [internal/services/auth/delivery/mocks\_test.go](/internal/services/auth/delivery/mocks_test.go) | Go | 20 | 0 | 7 | 27 |
| [internal/services/auth/delivery/validation.go](/internal/services/auth/delivery/validation.go) | Go | 46 | 0 | 8 | 54 |
| [internal/services/auth/repository/memory.go](/internal/services/auth/repository/memory.go) | Go | 40 | 0 | 13 | 53 |
| [internal/services/auth/repository/memory\_test.go](/internal/services/auth/repository/memory_test.go) | Go | 118 | 0 | 20 | 138 |
| [internal/services/auth/repository/postgres.go](/internal/services/auth/repository/postgres.go) | Go | 94 | 0 | 23 | 117 |
| [internal/services/auth/repository/postgres\_test.go](/internal/services/auth/repository/postgres_test.go) | Go | 116 | 0 | 38 | 154 |
| [internal/services/auth/security/token.go](/internal/services/auth/security/token.go) | Go | 123 | 2 | 27 | 152 |
| [internal/services/auth/security/token\_test.go](/internal/services/auth/security/token_test.go) | Go | 246 | 0 | 32 | 278 |
| [internal/services/auth/usecase/auth.go](/internal/services/auth/usecase/auth.go) | Go | 69 | 1 | 18 | 88 |
| [internal/services/auth/usecase/auth\_test.go](/internal/services/auth/usecase/auth_test.go) | Go | 120 | 0 | 40 | 160 |
| [internal/services/auth/usecase/errors.go](/internal/services/auth/usecase/errors.go) | Go | 6 | 0 | 3 | 9 |
| [internal/services/auth/usecase/mock\_repository.go](/internal/services/auth/usecase/mock_repository.go) | Go | 45 | 16 | 12 | 73 |
| [internal/services/seeker/delivery/profile/handler.go](/internal/services/seeker/delivery/profile/handler.go) | Go | 76 | 0 | 14 | 90 |
| [internal/services/seeker/delivery/profile/handler\_test.go](/internal/services/seeker/delivery/profile/handler_test.go) | Go | 243 | 0 | 19 | 262 |
| [internal/services/seeker/delivery/profile/mapper.go](/internal/services/seeker/delivery/profile/mapper.go) | Go | 82 | 0 | 6 | 88 |
| [internal/services/seeker/delivery/resume/handler.go](/internal/services/seeker/delivery/resume/handler.go) | Go | 13 | 0 | 5 | 18 |
| [internal/services/seeker/delivery/resume/handler\_test.go](/internal/services/seeker/delivery/resume/handler_test.go) | Go | 22 | 0 | 4 | 26 |
| [internal/services/seeker/repository/profile/postgres.go](/internal/services/seeker/repository/profile/postgres.go) | Go | 108 | 0 | 14 | 122 |
| [internal/services/seeker/repository/profile/postgres\_test.go](/internal/services/seeker/repository/profile/postgres_test.go) | Go | 131 | 0 | 25 | 156 |
| [internal/services/seeker/repository/resume/postgres.go](/internal/services/seeker/repository/resume/postgres.go) | Go | 251 | 0 | 29 | 280 |
| [internal/services/seeker/repository/resume/postgres\_test.go](/internal/services/seeker/repository/resume/postgres_test.go) | Go | 193 | 0 | 45 | 238 |
| [internal/services/seeker/usecase/profile/image\_extra\_test.go](/internal/services/seeker/usecase/profile/image_extra_test.go) | Go | 294 | 0 | 7 | 301 |
| [internal/services/seeker/usecase/profile/mock\_repository.go](/internal/services/seeker/usecase/profile/mock_repository.go) | Go | 104 | 28 | 24 | 156 |
| [internal/services/seeker/usecase/profile/profile.go](/internal/services/seeker/usecase/profile/profile.go) | Go | 96 | 1 | 13 | 110 |
| [internal/services/seeker/usecase/profile/profile\_test.go](/internal/services/seeker/usecase/profile/profile_test.go) | Go | 82 | 0 | 25 | 107 |
| [internal/services/seeker/usecase/resume/mock\_repository.go](/internal/services/seeker/usecase/resume/mock_repository.go) | Go | 100 | 26 | 22 | 148 |
| [internal/services/seeker/usecase/resume/resume.go](/internal/services/seeker/usecase/resume/resume.go) | Go | 106 | 1 | 15 | 122 |
| [internal/services/seeker/usecase/resume/resume\_test.go](/internal/services/seeker/usecase/resume/resume_test.go) | Go | 226 | 0 | 52 | 278 |
| [internal/services/vacancy/delivery/company/handler.go](/internal/services/vacancy/delivery/company/handler.go) | Go | 76 | 0 | 14 | 90 |
| [internal/services/vacancy/delivery/company/handler\_test.go](/internal/services/vacancy/delivery/company/handler_test.go) | Go | 206 | 0 | 19 | 225 |
| [internal/services/vacancy/delivery/company/mapper.go](/internal/services/vacancy/delivery/company/mapper.go) | Go | 53 | 0 | 6 | 59 |
| [internal/services/vacancy/delivery/vacancy/handler.go](/internal/services/vacancy/delivery/vacancy/handler.go) | Go | 107 | 0 | 13 | 120 |
| [internal/services/vacancy/delivery/vacancy/handler\_test.go](/internal/services/vacancy/delivery/vacancy/handler_test.go) | Go | 175 | 0 | 14 | 189 |
| [internal/services/vacancy/delivery/vacancy/mapper.go](/internal/services/vacancy/delivery/vacancy/mapper.go) | Go | 47 | 0 | 3 | 50 |
| [internal/services/vacancy/repository/company/postgres.go](/internal/services/vacancy/repository/company/postgres.go) | Go | 106 | 0 | 13 | 119 |
| [internal/services/vacancy/repository/vacancy/applicant.go](/internal/services/vacancy/repository/vacancy/applicant.go) | Go | 122 | 0 | 15 | 137 |
| [internal/services/vacancy/repository/vacancy/application\_test.go](/internal/services/vacancy/repository/vacancy/application_test.go) | Go | 132 | 0 | 24 | 156 |
| [internal/services/vacancy/repository/vacancy/category.go](/internal/services/vacancy/repository/vacancy/category.go) | Go | 26 | 0 | 8 | 34 |
| [internal/services/vacancy/repository/vacancy/memory.go](/internal/services/vacancy/repository/vacancy/memory.go) | Go | 20 | 0 | 7 | 27 |
| [internal/services/vacancy/repository/vacancy/memory\_test.go](/internal/services/vacancy/repository/vacancy/memory_test.go) | Go | 15 | 0 | 4 | 19 |
| [internal/services/vacancy/repository/vacancy/postgres.go](/internal/services/vacancy/repository/vacancy/postgres.go) | Go | 433 | 1 | 70 | 504 |
| [internal/services/vacancy/repository/vacancy/postgres\_test.go](/internal/services/vacancy/repository/vacancy/postgres_test.go) | Go | 208 | 0 | 30 | 238 |
| [internal/services/vacancy/usecase/company/company.go](/internal/services/vacancy/usecase/company/company.go) | Go | 45 | 0 | 9 | 54 |
| [internal/services/vacancy/usecase/company/image.go](/internal/services/vacancy/usecase/company/image.go) | Go | 58 | 0 | 6 | 64 |
| [internal/services/vacancy/usecase/vacancy/applicant.go](/internal/services/vacancy/usecase/vacancy/applicant.go) | Go | 20 | 0 | 6 | 26 |
| [internal/services/vacancy/usecase/vacancy/category.go](/internal/services/vacancy/usecase/vacancy/category.go) | Go | 8 | 0 | 4 | 12 |
| [internal/services/vacancy/usecase/vacancy/coverage\_extra\_test.go](/internal/services/vacancy/usecase/vacancy/coverage_extra_test.go) | Go | 262 | 0 | 28 | 290 |
| [internal/services/vacancy/usecase/vacancy/mock\_repository.go](/internal/services/vacancy/usecase/vacancy/mock_repository.go) | Go | 175 | 40 | 36 | 251 |
| [internal/services/vacancy/usecase/vacancy/vacancy.go](/internal/services/vacancy/usecase/vacancy/vacancy.go) | Go | 238 | 1 | 36 | 275 |
| [internal/services/vacancy/usecase/vacancy/vacancy\_test.go](/internal/services/vacancy/usecase/vacancy/vacancy_test.go) | Go | 180 | 0 | 48 | 228 |
| [internal/services/vacancy/usecase/vacancy/validation.go](/internal/services/vacancy/usecase/vacancy/validation.go) | Go | 90 | 0 | 20 | 110 |
| [internal/services/vacancy/usecase/vacancy/validation\_test.go](/internal/services/vacancy/usecase/vacancy/validation_test.go) | Go | 59 | 0 | 7 | 66 |
| [internal/shared/models/applicant.go](/internal/shared/models/applicant.go) | Go | 47 | 0 | 10 | 57 |
| [internal/shared/models/application.go](/internal/shared/models/application.go) | Go | 42 | 0 | 9 | 51 |
| [internal/shared/models/application\_options.go](/internal/shared/models/application_options.go) | Go | 38 | 0 | 8 | 46 |
| [internal/shared/models/category.go](/internal/shared/models/category.go) | Go | 5 | 0 | 2 | 7 |
| [internal/shared/models/domain\_options\_test.go](/internal/shared/models/domain_options_test.go) | Go | 31 | 0 | 4 | 35 |
| [internal/shared/models/profile.go](/internal/shared/models/profile.go) | Go | 53 | 0 | 11 | 64 |
| [internal/shared/models/resume.go](/internal/shared/models/resume.go) | Go | 27 | 0 | 6 | 33 |
| [internal/shared/models/role\_extra\_test.go](/internal/shared/models/role_extra_test.go) | Go | 38 | 0 | 6 | 44 |
| [internal/shared/models/structured.go](/internal/shared/models/structured.go) | Go | 38 | 0 | 8 | 46 |
| [internal/shared/models/user.go](/internal/shared/models/user.go) | Go | 28 | 0 | 8 | 36 |
| [internal/shared/models/user\_test.go](/internal/shared/models/user_test.go) | Go | 20 | 0 | 3 | 23 |
| [internal/shared/models/vacancy.go](/internal/shared/models/vacancy.go) | Go | 58 | 0 | 13 | 71 |
| [internal/shared/models/work\_options.go](/internal/shared/models/work_options.go) | Go | 72 | 0 | 16 | 88 |
| [internal/shared/password/password.go](/internal/shared/password/password.go) | Go | 14 | 0 | 4 | 18 |
| [internal/shared/password/password\_test.go](/internal/shared/password/password_test.go) | Go | 43 | 0 | 10 | 53 |
| [internal/shared/profileimage/image.go](/internal/shared/profileimage/image.go) | Go | 124 | 0 | 12 | 136 |
| [internal/usecase/application/application.go](/internal/usecase/application/application.go) | Go | 109 | 1 | 21 | 131 |
| [internal/usecase/application/application\_test.go](/internal/usecase/application/application_test.go) | Go | 134 | 0 | 31 | 165 |
| [internal/usecase/application/mock\_repository.go](/internal/usecase/application/mock_repository.go) | Go | 151 | 38 | 34 | 223 |
| [internal/usecase/config.go](/internal/usecase/config.go) | Go | 31 | 0 | 4 | 35 |

[Summary](results.md) / Details / [Diff Summary](diff.md) / [Diff Details](diff-details.md)