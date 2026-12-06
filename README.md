# MySchool

A web application built with a Go backend (`net/http` + `pgx/v5` + PostgreSQL) and standalone HTML/CSS frontend pages for school management.

## Features

* **Role-Based Access**: Supports `student`, `teacher`, and `admin` roles with JWT authentication and profile management.
* **Attendance**: Teachers can view and toggle daily student attendance by class and subject.
* **Routine**: Admins can configure class and break slots, while students and teachers can filter and view routines by class and subject.
* **Calendar**: Displays a yearly calendar with regular days, holidays, and events, with admin day updates.
* **Notepad**: Teachers can keep notes for themselves and add reminders for future work/event.
* **Q&A & Notices**: Students can ask subject questions, teachers/admins can reply, and teachers can post class notices.
* **Notification**: Every user gets notification about relevant updates, like notices, assignments or Q&A updates.
* **User & Subject Management**: Admins can manage user roles, classes, assigned subjects, and the subjects catalog.
* **Profile**: Users can see their profile information, and update credentials like e-mail, phone number and password.

<img width="1917" height="908" alt="image" src="https://github.com/user-attachments/assets/7cadfb06-2a95-48dd-a1d8-c75055be5c48" />
<img width="1917" height="655" alt="image" src="https://github.com/user-attachments/assets/ec2a20fc-cb3f-4003-aefc-e64e35cade1b" />
<img width="1917" height="902" alt="image" src="https://github.com/user-attachments/assets/fb423d1b-dd4e-4c78-be27-86a3477d256c" />
<img width="1917" height="902" alt="image" src="https://github.com/user-attachments/assets/3ae04a46-6ac3-4b3c-8246-0fdb278e6ca5" />

## Setup & Run

1. Create a PostgreSQL database and configure .env from .env.example.
3. Run the server:

```bash
go run .
```
