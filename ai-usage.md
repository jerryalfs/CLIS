# How I used AI on this submission

## 1. Tools

Tools: Claude code, model - Claude Opus 5.5 (high), with its file and code tools, no other AI tools being used

MCP:
- claude docs (the explainer doc, "Customer Identity and Lifecycle Sync: background, goals and solution", my working document)
- claude artifacts (the 17-slide presentation deck)
- visualize (the inline diagrams in our chat: the package-layout and "canonical" explanations)
- memory (remember my preferences for every session)

no real salesforce, hubspot or company system connected, only invented data.

## 2. How i work with AI

I used it the way i do work with my team, as tech owner on bytedance and manager on current company. i do set the direction, structure and guardrails, what need to be research and drafted the high level first, after review the high level from ai with my understanding read the task we do brainstorming to make sure reach the same goals, we do arguing to make sure all cases got covered

## 3. From high level to design.md

after high level done and have clear plans, translate into technical solution which is design.md, after getting generate i do review the solution to make sure it's match with high level docs that we already create and give my thoughts about implementation in slice of code to make sure the design.md cover that

## 4. Architecture and slice of code

architecture and slice of code, i do give my thought first, especially ground rules was clear and red flag + out of scope also clear enough on task.pdf, base on that i do make sure didnt do overengineering by giving my ideas and thoughts, since the time limited only 4 hours, i do make sure it's only cover that time not more.

i do give my ideas for architecture, first thing first, because usually i do work using ideal architecture i do propose clean arch with detail backbone from my idea, and after googling and seek current implementation clean arch across AI too, i can see improvement from my usual implementation, which is implement domain, not only delivery-usecase-repo, because when code got bigger it will bloated in usecase part that handle business logic, i do propose ai to review my idea and counter with his thoughts, with that can be seen on the slice of code, have proper architecture, and the way handle idempotency, i do share base on my experience, after getting generate the backbone i do review until found the best backbone with this cases, and then decide something like this

```
├── cmd/api/main.go
└── internal/
    ├── domain/
    │   ├── errors.go
    │   └── order.go                 # Order struct + OrderRepository interface
    │
    ├── repository/
    │   └── order/
    │       ├── repository.go        # Cache-aside decorator / New(pg, rdb) returning domain.OrderRepository
    │       ├── postgres/
    │       │   └── order_pg.go      # Implements domain.OrderRepository (imports domain only)
    │       └── redis/
    │           └── order_cache.go   # Cache/TTL ops (imports domain only)
    │
    ├── usecase/
    │   └── order/
    │       ├── usecase.go           # Usecase struct + New(repo domain.OrderRepository)
    │       ├── create.go
    │       └── get.go
    │
    └── delivery/
        └── http/
            ├── delivery.go          # Shared router + middleware + route registration
            └── order_handler.go     # Handler + DTOs + consumer-side OrderUsecase interface
```

name just example

## 5. Implement the code

after good to go, i do asking ai to implement the code with my style for testing which is table driven design, and the code should be implement end to end context from parent to data stream, purpose for observability, and implement devel config

## 6. Review code

and then review code, every package. if there is something i cant explain by myself, i ask ai to explain it until i really understand, for example why we keep memory store and postgres both, which locking we use (pessimistic row lock, not distributed lock) and why, is idempotency already covered, and what happen if our pbc die.

## 7. Test it by myself

i dont just trust the result, i run it by myself. postman collection 33 of 33 passed, on memory and also on postgres. integration test on postgres 16 on my machine, all 5 passed. i also check the database directly (inbox, outbox and audit log), i can see the duplicate message rejected by database and the hubspot write success after 3 attempts.

## 8. Mistakes we found

from review and testing we found some mistakes from ai output, and fixed before submit:
- edge case list mark 5 cases as built, but actually only designed
- ai said hubspot "lead" update is conflict, but from my database it's accepted and then outranked by the won deal
- outage D18 explanation not match with the real sql
- some part of design.md not match with the code, so we check it line by line and mark which one only designed

## 9. Scope

i ask ai should we build the out of scope things like ui, auth, deployment. we decide no, because it's clearly out of scope and only make the submission bigger. also review decision and replay, we keep it designed only, not build, to keep inside 4 hours.

## 10. Docs

since the app is for sales and marketing, i ask to use easy words everywhere and add glossary, so nobody mistakenly understand. for glossary i want it clear which one existing today and which one our proposal. every sentence that not clear for me, i ask ai to explain and rewrite it.

## 11. Summary

decision, architecture and guardrails from me, ai help research, draft and write most of the code and text inside that. i review all of it and test it by myself, so i can explain and defend any part of it.