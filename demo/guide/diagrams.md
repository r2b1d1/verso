# Diagrams

Click **Edit** to change the code of a diagram; the drawing below it follows. The diagram button in the toolbar
adds a new one. Everything is drawn in your browser.

## Mermaid flowchart

```mermaid
flowchart LR
  A[Open a file] --> B{Change it?}
  B -- yes --> C[Edit]
  C --> D[Save]
  B -- no --> E[Read]
```

## Mermaid sequence

```mermaid
sequenceDiagram
  actor You
  participant Browser
  participant mdtap
  You->>Browser: Press Ctrl+S
  Browser->>mdtap: Save
  mdtap-->>Browser: Saved
```

## PlantUML sequence

```plantuml
@startuml
actor You
participant mdtap
database Disk
You -> mdtap : Save
mdtap -> Disk : Write the file
Disk --> mdtap : Done
mdtap --> You : Saved
@enduml
```

## PlantUML classes

```plantuml
@startuml
class Server
class Workspace {
  +Read(path)
  +Save(path, content)
}
Server --> Workspace : uses
@enduml
```

Back to the [start](../README.md).
