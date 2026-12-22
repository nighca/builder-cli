# Project models

Use `models.Load` to construct a project from a
[`files.Files`](../files/) collection. Each project root needs its own
`builder-meta.json`. A game also needs `assets/index.json`.

## File sources and archives

`files.FromBytes(name, data)` copies bytes. `files.New(info, open)`
accepts a function that opens a fresh `fs.File` on each call. Keep the
backing source stable until the last read. The map key determines the path.
Use `key := new(files.MetadataKey[T])` once per application-defined attribute.
Share the key to call `file.SetMetadata(key, value)` and `file.Metadata(key)`. Metadata stays
with the file instance in memory and does not affect disk or archive contents.

Use `files.FromFS` and `collection.FS()` to adapt a standard filesystem.
`FromFS` includes all regular files, including unrelated files in a local tree.

Use [xbp](../storage/xbp/) to read and write project archives. Call
`xbp.Read(r, size)` followed by `models.Load` to open an archive.
Keep the reader open while using its files. The uncompressed size limit
is 512 MiB. Media decompression and checksum errors may surface on read.
To export a project, pass the result of `p.Files()` to `xbp.Write(w, collection)`.

## Packages

Use `models.Load` to select the project type from metadata.
Pass the concrete project to operations that need a specific format.

| Project type | Package | Model |
| --- | --- | --- |
| `game` | [game](game/) | `*game.Project` |
| `guided-lesson` | [guidedlesson](guidedlesson/) | `*guidedlesson.Project` |
| `playground-lesson` | [playgroundlesson](playgroundlesson/) | `*playgroundlesson.Project` |

The [shared implementation](internal/base/) handles metadata, JSON documents,
file discovery and diagnostics. Each domain owns its resource rules and export.
A Playground lesson uses the game package for its embedded project.

## Inspect and edit

Read and edit metadata directly on the project with methods such as
`p.DisplayName()` and `p.SetDisplayName(name)`. `ExtraSettings()` returns
a copy. Use `SetExtraSettings()` to apply changes. To inspect extension fields, read the corresponding JSON
file from the collection returned by `p.Files()`.

`Project` is the shared interface for metadata and serialization. Assert
the concrete type to use operations specific to a project. For example,
`lesson.Embedded()` returns a `*game.Project` with its own metadata
and files. Both `Sprites()` and `Sprite(name)` access the same editable
sprites in that game.

Use `g.Stage().Script()` and `g.Stage().SetScript(code)` for the stage script.
Sprites provide the same methods for their own scripts. Stage dimensions and
drawing order are snapshots. Use `SetViewport` and `SetMapSize` to change
dimensions, or pass nil to clear them. Use `SetMapMode`, `SetCameraTarget`
and `SetTilemapPath` to select a layout, an existing sprite or a map under
`assets/`. An empty string clears the corresponding setting.

Resource collections support listing, lookup, addition and removal by name.
For example, `sprite, err := g.AddSprite("Cat")` returns a sprite ready for
`sprite.AddCostume("idle", image)`. Use `g.RemoveSprite("Cat")` to remove it.
New media use the source filename with a suffix if needed. Check
`ProjectPath()` for the actual path. Additions leave optional editor IDs unset.

Remove a monitor before deleting its target sprite and remove animations
before deleting costumes in their frame ranges. Removing a sprite clears
its camera and order references. Removing a sound clears its animation
actions. Removing a font updates stage and monitor preferences. The models
leave script text alone and retain files shared by other known resources.

Within one loaded project, adding a resource, looking it up by name and
finding it in a list all return the same pointer. Each list is a separate
slice. Discard references to removed resources. Adding a resource with the
same name creates a new object.

Renaming a resource preserves its identity. After
`sound, err := g.Sound("pop")` succeeds, calling `sound.SetName("ding")`
updates the name, file paths and animation references. Previously retrieved
animations report the updated name through `OnStartSound()` or `OnPlaySound()`.
`ProjectPath()` is relative to the owning project.
`File()` and an optional project `Thumbnail()`
return reusable sources. Close the handle returned by `Open()` or use
`ReadAll()` for small files.

Use `Image.SetFile(file)` or `Video.SetFile(file, width, height)` to change
lesson media at its existing path. Supply both dimensions in pixels or
pass two zeros for unknown dimensions. The caller chooses bytes appropriate
for the file format.

Scripts and text setters reject invalid UTF-8. Animations report 25 fps
when the rate is missing or zero. The original configuration stays intact.

Sprites and sounds follow editor order, with
unlisted resources first in name order. The stage's `DrawingOrder()` is
independent of that order.

```go
func moveHero(dir string, dryRun bool) (localdir.Changes, error) {
    d, err := localdir.Open(dir)
    if err != nil {
        return localdir.Changes{}, err
    }
    p, err := models.Load(d.Files())
    if err != nil {
        return localdir.Changes{}, err
    }
    g, ok := p.(*game.Project)
    if !ok {
        return localdir.Changes{}, fmt.Errorf("expected a game project")
    }
    hero, err := g.Sprite("Hero")
    if err != nil {
        return localdir.Changes{}, err
    }
    if err := hero.SetPosition(88, 22); err != nil {
        return localdir.Changes{}, err
    }
    next, err := p.Files()
    if err != nil {
        return localdir.Changes{}, err
    }
    changes, err := d.Preview(next)
    if err != nil || dryRun {
        return changes, err
    }
    return changes, d.Save(next)
}
```

For lesson operations, switch on `p.(type)`. A `*guidedlesson.Project`
exposes its entrypoint and Markdown prompt. A `*playgroundlesson.Project`
exposes its program, media and editor settings. Its `Embedded()` project
is included when the lesson exports its files. Use `lesson.Embedded().Files()` for just
the game, with paths relative to its own root.

## Load errors

`models.Load` checks project structure and resource references before returning
a project. On failure it returns a nil project. Use
`errors.AsType[models.ValidationError](err)` to locate the first reported problem
by project-relative path and optional JSON Pointer. The error can include
multiple problems joined with `errors.Join`, as well as I/O errors.
Loading does not compile scripts or decode media.

## File boundaries

- [localdir](../storage/localdir/) indexes regular files with `localdir.Open`. It skips
  symlinks and the names `.env`, `.env.*`, `.git` and `.DS_Store` at any depth
  (case-insensitive). Other files, including README files and unknown assets,
  are part of the project. Review the file set before sharing it.
- `models.Load` preserves all supplied files, including unknown ones.
  `xbp.Write` packages exactly the files supplied by the caller.
- Pass the **complete** output of `p.Files()` to `d.Preview` and `d.Save`.
  Missing paths are deletions. Saving only an embedded game into the lesson
  directory would delete the outer lesson files.
- Unchanged configurations reuse their original bytes. Each model edits
  its own JSON object and preserves untouched fields. Edited documents
  may change formatting. Replacing an entire object replaces its contents.
  Sound renames update structured animation actions and leave scripts alone.
- `Preview` checks affected paths against the original snapshot.
  Local file checks use file identity, size and modification time.
  Reopen a directory after external edits.
  `Save` repeats the check before writing. Use `errors.As` with
  `*localdir.ConflictError` to identify the affected path. Coordinate concurrent writers separately. If a write
  fails partway through a save, reopen the directory to inspect its state.

The temporary module replacement pins the Project Spec revision from
[goplus/builder#3914](https://github.com/goplus/builder/pull/3914).
Switch to the upstream module after that PR lands.
