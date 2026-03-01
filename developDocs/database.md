# 数据库 Schema

> MySQL 8.0, 数据库名: `word_random_check`, 用户: `wrc`, 密码: `wrcpass`
> 表结构由 GORM AutoMigrate 管理（`backend/internal/db/migrate.go`）

## 表结构

### users
| 列 | 类型 | 约束 | 说明 |
|----|------|------|------|
| id | bigint unsigned | PK, auto_increment | |
| username | varchar(64) | UNIQUE, NOT NULL | 用户名 |
| password_hash | varchar(255) | NOT NULL | bcrypt 哈希 |
| created_at | datetime(3) | | |

### vocab_sets
| 列 | 类型 | 约束 | 说明 |
|----|------|------|------|
| id | bigint unsigned | PK, auto_increment | |
| owner_user_id | bigint unsigned | INDEX, NOT NULL | 所属用户 |
| name | varchar(255) | NOT NULL | 集合名称（如"八下知识点"） |
| created_at | datetime(3) | | |

### vocab_items
| 列 | 类型 | 约束 | 说明 |
|----|------|------|------|
| id | bigint unsigned | PK, auto_increment | |
| vocab_set_id | bigint unsigned | INDEX, NOT NULL | 所属词库集合 |
| unit | varchar(64) | INDEX, NOT NULL | 单元（如 Unit1） |
| en | varchar(255) | INDEX, NOT NULL | 英文 |
| zh | varchar(1024) | NOT NULL | 中文释义 |
| extra_json | json | | 扩展字段，BeforeCreate 钩子自动填 `{}` |
| created_at | datetime(3) | | |

### imports
| 列 | 类型 | 约束 | 说明 |
|----|------|------|------|
| id | bigint unsigned | PK, auto_increment | |
| user_id | bigint unsigned | INDEX, NOT NULL | 上传用户 |
| vocab_set_id | bigint unsigned | INDEX, NOT NULL | 目标词库集合 |
| filename | varchar(255) | NOT NULL | 原始文件名 |
| status | varchar(32) | INDEX, NOT NULL | processing → ready → confirmed / failed |
| created_at | datetime(3) | | |

### import_candidates
| 列 | 类型 | 约束 | 说明 |
|----|------|------|------|
| id | bigint unsigned | PK, auto_increment | |
| import_id | bigint unsigned | INDEX, NOT NULL | 所属导入任务 |
| unit | varchar(64) | INDEX, NOT NULL | 解析出的单元 |
| en | varchar(255) | NOT NULL | 解析出的英文 |
| zh | varchar(1024) | NOT NULL | 解析出的中文 |
| raw_line | varchar(2048) | NOT NULL | 原始文本行 |
| page | int | NOT NULL, default 0 | 页码（0 表示未知/未记录） |
| confidence | double | NOT NULL, default 0 | 解析置信度（0~1） |
| meta_json | json | | 元信息（抽取器、原因、AI/OCR 标记等） |
| created_at | datetime(3) | | |

### practice_sessions
| 列 | 类型 | 约束 | 说明 |
|----|------|------|------|
| id | bigint unsigned | PK, auto_increment | |
| user_id | bigint unsigned | INDEX, NOT NULL | |
| vocab_set_id | bigint unsigned | INDEX, NOT NULL | |
| mode | varchar(64) | NOT NULL | 如 `en_to_zh/mcq` |
| units_json | json | | 练习范围，如 `["Unit1","Unit2"]` |
| created_at | datetime(3) | | |

### practice_questions
| 列 | 类型 | 约束 | 说明 |
|----|------|------|------|
| id | bigint unsigned | PK, auto_increment | |
| session_id | bigint unsigned | INDEX, NOT NULL | |
| vocab_item_id | bigint unsigned | INDEX, NOT NULL | 对应的词条 |
| direction | varchar(16) | INDEX, NOT NULL | en_to_zh / zh_to_en |
| question_type | varchar(16) | INDEX, NOT NULL | mcq / input |
| prompt | varchar(1024) | NOT NULL | 题面 |
| options_json | json | | 选择题选项 `["A","B","C","D"]` |
| correct_answer | varchar(1024) | NOT NULL | 正确答案 |
| created_at | datetime(3) | | |

### practice_answers
| 列 | 类型 | 约束 | 说明 |
|----|------|------|------|
| id | bigint unsigned | PK, auto_increment | |
| question_id | bigint unsigned | UNIQUE, NOT NULL | 一题一答 |
| user_answer | varchar(1024) | NOT NULL | 用户作答 |
| is_correct | tinyint(1) | INDEX, NOT NULL | 是否正确 |
| duration_ms | bigint | NOT NULL | 答题耗时(ms) |
| created_at | datetime(3) | | |

## 关系总览

```
User 1──N VocabSet 1──N VocabItem
User 1──N Import 1──N ImportCandidate
User 1──N PracticeSession 1──N PracticeQuestion 1──1 PracticeAnswer
VocabSet 1──N PracticeSession
VocabItem 1──N PracticeQuestion
```
