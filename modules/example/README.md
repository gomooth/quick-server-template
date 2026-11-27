# example 示例模块

ecode: 6xxx

示例模块是脚手架（mooth new-module）生成物的范本：演示定时任务、一次性命令、
三种引擎的消费者声明，以及经 `account.UserBriefs` facade 只读消费其他模块。

- 定时任务：`example.simple`（*/10 * * * *）
- 命令：`example-simple`（-mode=cmd -cmd.name=example-simple -cmd.args=ver:v1）
- 消费者：redis(test) / kafka(example-data) / httpsqs(test)
