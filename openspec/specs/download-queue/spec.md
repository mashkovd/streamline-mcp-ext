# download-queue Specification

## Purpose

Following downloads and changing them: pause, resume, cancel, and put another release in the place
of one that is running. Only films and series are served, although Streamline's queue holds music and
books as well. Streamline has a replace of its own, which picks a release by itself and
blocklists the old one. The extension does not use it, so that the person's choice counts.

## Requirements

### Requirement: Films and series only
Every tool that lists downloads or acts on one SHALL serve only a download that Streamline names a
film, or an episode, a season or a series for. The ID of any other download SHALL be answered like
one that does not exist, before anything is changed. Its title SHALL NOT appear in any answer.

#### Scenario: A book is downloading beside a film
- **WHEN** the queue is asked for
- **THEN** the film is listed, and `not_shown` is 1, with a note on what it counts and without the title of the book

#### Scenario: Only a book is downloading
- **WHEN** the queue is asked for
- **THEN** the list is empty, and the answer does not say that nothing is downloading

#### Scenario: The ID of a book
- **WHEN** the ID of a book in the queue or in the history is given to `download_status`, `control_download`, `cancel_download`, `download_alternatives` or `replace_download`
- **THEN** the answer is the one for an unknown ID, and the book goes on downloading

#### Scenario: The title was deleted from the library
- **WHEN** a title is deleted while its download is running
- **THEN** Streamline takes the download out of its queue, so it is neither listed nor counted, although its torrent goes on in the client
- **AND** the description of `download_queue` says so

#### Scenario: An entry without a title
- **WHEN** Streamline names no title for a download in its queue
- **THEN** it is counted and not served, since it cannot be told what it is of

### Requirement: Showing the queue
The server SHALL list the active downloads with state and progress, and with size, speed and time left
when Streamline tells them. The size SHALL be the one that the indexer gave for the release, or that of
the chosen files if Streamline loads only some. Streamline repeats the last state of a torrent that it cannot read and
does not mark it; the description of the tool SHALL say so.

#### Scenario: The size is not known
- **WHEN** Streamline has no size for a download, or gives zero
- **THEN** `size_bytes` is left out

#### Scenario: The queue cannot be read
- **WHEN** Streamline does not give a readable queue
- **THEN** the tool gives an error, not an empty queue

### Requirement: Finding one download
`download_status` SHALL look in the queue and then in the whole history. It SHALL say "not found"
only when it has read both, with a queue that is not older than the question.

#### Scenario: The history cannot be read to its end
- **WHEN** the download is not in the queue and a page of the history fails
- **THEN** the tool says that it could not read the history, not that there is no such download

#### Scenario: An imported download
- **WHEN** the download has been imported
- **THEN** the answer has the IDs of the title as far as they are known, and never says that it is ready to play
- **AND** Jellyfin is not asked, since a silent one would cost the whole answer

### Requirement: Pause and resume
The server SHALL pause or resume one download on request and report it as done only when Streamline
confirmed it. Streamline allows this, like cancelling and replacing, only to an
administrator's full key.

#### Scenario: A member's key
- **WHEN** a member asks to pause a download
- **THEN** it goes on, and the tool says that the role is too low

#### Scenario: The answer is lost or makes no sense
- **WHEN** Streamline does not answer, fails, or something else answers in its place, also with a refusal in words that Streamline is not known to use
- **THEN** the tool gives an error saying that it is not known whether the download was paused or resumed, and to look at the queue

### Requirement: Only unfinished downloads are cancelled
The server SHALL cancel only a download that is still downloading, stalled, paused or in error and
not complete. It SHALL answer `NOT_CANCELLABLE` for one that is finished, being imported or held.

#### Scenario: A finished download
- **WHEN** a download is complete and waits to be imported
- **THEN** it is left alone, and the answer begins with `NOT_CANCELLABLE`

#### Scenario: Another download of the title has finished
- **WHEN** another download of the same movie or episode is complete, importing or held in the queue, and their files are not known to have different names
- **THEN** the answer begins with `NOT_CANCELLABLE` and says why, and both are left alone, also when that one finishes during the proof

#### Scenario: Another download of the title may have finished
- **WHEN** another download of the same movie or episode is not proved to be unfinished, see "Other downloads of the title", and their files are not known to have different names
- **THEN** the tool says that the download was not cancelled, which one stands in the way and when to try again, without `NOT_CANCELLABLE`, and both are left alone

#### Scenario: Another download of the title has failed
- **WHEN** another download of the same movie or episode is in the history as failed, it is not known to have left no files, and their files are not known to have different names
- **THEN** the tool says that the download was not cancelled, which one stands in the way and what an administrator can do, and both are left alone

#### Scenario: Cancelled already
- **WHEN** the download is neither in the queue nor in the history
- **THEN** the tool says that it was cancelled already or never existed, and changes nothing

### Requirement: No removal without a proof
Removing a torrent deletes its files, also those of one that has finished. So the server SHALL stop a
download first and remove it only after a proof that its client reported it as stopped and unfinished.
A status that Streamline only repeats is no proof, however new the queue is. Without the proof the
download SHALL stay and go on as before: running again, or paused if it was paused. One that is in an
error SHALL never be started, and the answer SHALL say that it may be paused now.

#### Scenario: A running download
- **WHEN** an administrator cancels a running download
- **THEN** it is stopped, proved to be unfinished and removed, and its release is not blocklisted

#### Scenario: Finished, but Streamline cannot read it
- **WHEN** the queue goes on saying paused or error at an old progress, because Streamline cannot read the torrent, and the torrent has finished
- **THEN** it is not removed, and the tool says that the download was not cancelled and is not known to be unfinished

#### Scenario: It leaves the queue during the call
- **WHEN** the download was stopped or started by this call and is then in neither list, because another call cancelled it or its title was deleted from the library
- **THEN** the tool names both, says that in the second case the torrent may still be in the client, paused or running, and does not say that nothing was changed

#### Scenario: Its client is not known
- **WHEN** Streamline's list of download clients cannot be read, or does not have the client of this download, or has it with an unknown type
- **THEN** nothing is changed, and the tool says why

#### Scenario: The answer to the stop makes no sense
- **WHEN** something else answers the stop in Streamline's place, with a success, a redirect or a refusal
- **THEN** the same proof decides, and the download is removed only with it

#### Scenario: Streamline does not find it to stop
- **WHEN** the stop is answered with "not found"
- **THEN** the tool says that the download is gone only if the newer queue does not have it either

#### Scenario: Too little time
- **WHEN** so much of the 30 seconds has passed that the proof and the removal might not fit
- **THEN** the download is not removed, and the tool says so

#### Scenario: It cannot be brought back
- **WHEN** resuming or pausing it again fails as well
- **THEN** the tool says that the download may have been left paused, or may be running

#### Scenario: Another program between the proof and the removal
- **WHEN** something else resumes the torrent after the proof, and it finishes before the removal arrives
- **THEN** its files are deleted. Streamline has no removal under a condition, so the server cannot prevent this; it sends the removal at once after the proof

#### Scenario: Cut off by Streamline
- **WHEN** Streamline ends the call after 30 seconds, before the removal
- **THEN** the download can be left paused, or running if it was paused, see `streamline-access`

### Requirement: The proof in the built-in client
For Streamline's built-in client the proof SHALL be the torrent itself, read after the stop: paused,
below 100 percent, and of a known size if it has files.

#### Scenario: Finished in the built-in client
- **WHEN** the built-in client has the torrent at 100 percent, also as paused
- **THEN** it is not removed, whatever the queue says

### Requirement: The proof in any other client
For any other client the proof SHALL be a queue from after the stop in which, below 100 percent, the
status has changed to paused, or to an error without a lower progress, or an error has a higher progress. The stop SHALL have been
answered while Streamline still gave the queue from before it. A download that was paused already
SHALL be resumed until the queue shows it running, and stopped again.

#### Scenario: An error that stays
- **WHEN** a download is in an error, and the stop changes neither that nor raises its progress
- **THEN** it is not removed and not started again, since a start can make its client check the files anew and a finished torrent look unfinished

#### Scenario: A start makes the client check the files
- **WHEN** a paused download has a lower progress after it was resumed for the proof
- **THEN** it is paused again and not removed

#### Scenario: It waits in the queue of its client
- **WHEN** a download that is shown as paused does not run when it is resumed
- **THEN** it is paused and not removed, and the tool says that this call has paused it if its client had only kept it waiting

#### Scenario: A paused download
- **WHEN** a paused download in another client than the built-in one is cancelled
- **THEN** it runs for about two seconds, is stopped again and removed

#### Scenario: It finishes while it runs for the proof
- **WHEN** a paused download finishes in the moment it is resumed
- **THEN** it is not removed, the answer begins with `NOT_CANCELLABLE`, and it is not paused again

#### Scenario: The stop is answered too late
- **WHEN** the client takes so long that somebody else's reading of the queue can fall between the first look and the stop
- **THEN** the download is not removed

### Requirement: Other downloads of the title
Another download of the same movie or episode can write to the same files. The server SHALL send no
removal unless their names are known to differ or the other download is proved to be unfinished by a
reading of now. It SHALL look before the download is stopped and again right before the removal, in the
queue and then in the download history, since the files of one that has left the queue can still be there.

#### Scenario: The proof in the built-in client
- **WHEN** the built-in client itself has the other torrent as loading, stalled or paused, below 100 percent and of a known size
- **THEN** it is unfinished, whatever the queue says

#### Scenario: The proof in any other client
- **WHEN** the queue has a speed for the other download, below 100 percent
- **THEN** it is unfinished; a status, a progress or a rising progress alone is no proof

#### Scenario: It finished before the call, and Streamline cannot read it
- **WHEN** the queue goes on showing the other download at an old progress, without a speed, and its torrent has finished
- **THEN** nothing is stopped, started or removed

#### Scenario: It is paused, stalled, in an error or being checked
- **WHEN** the other download is in another client than the built-in one and the queue has no speed for it
- **THEN** nothing is removed, and the tool says to try again when the queue shows a speed for it or when it has been imported, and where one can be removed if neither gets any data

#### Scenario: Its import has failed
- **WHEN** the history has the other download as failed, and Streamline does not say that it has no files
- **THEN** nothing is stopped, started or removed
- **AND** a release that was blocked by hand counts as one that still has its files, whatever `retryable` says

#### Scenario: It was imported
- **WHEN** the history has the other download as completed and imported, and the names are not known to differ
- **THEN** the download is removed, and the note and `shared_files` say that the torrent of the other one may have lost its files

#### Scenario: It leaves the queue during the call
- **WHEN** the other download was in the queue at the first look and is not at the last one
- **THEN** the history decides, and if it does not have it, nothing is removed and the tool says to try again

#### Scenario: The history cannot be read
- **WHEN** the download history fails, is incomplete or takes too long
- **THEN** nothing is removed, and the tool says that another download may have left files

#### Scenario: It cannot be read any more at the end
- **WHEN** it had a speed before the stop and has none after it
- **THEN** the download is not removed and goes on as before

#### Scenario: The list of the built-in client cannot be read
- **WHEN** it fails, is being restored, or does not have the other torrent
- **THEN** this is no proof, neither of another name nor of an unfinished torrent

#### Scenario: It finishes after the proof
- **WHEN** the other download finishes between the last look and the removal, and has files of the same name
- **THEN** its files are deleted, which the server cannot prevent, as with the download itself

### Requirement: Other episodes that are known to share files
A download of a release whose name has several episodes, such as S02E07E08, S02E07-E08 or S02E07-08, SHALL count as another
download of the title for each of them. A range over the end of a season, such as S01E12-S02E02, SHALL count for all episodes from the first to the
last, and a season pack for all of its season. So SHALL one of any other episode of the series that is known to have the same torrent,
or the same name on disk in the built-in client.

#### Scenario: A release of two episodes
- **WHEN** an episode is cancelled, and a release that names it beside another one is filed under the other one and has finished
- **THEN** nothing is stopped, started or removed, and the answer begins with `NOT_CANCELLABLE`

#### Scenario: From one season into the next
- **WHEN** a release named S01E12-S02E02 is cancelled, and a pack of season 2 or the release of S02E01 has finished and is still in the queue
- **THEN** nothing is stopped, started or removed, and the answer begins with `NOT_CANCELLABLE`

#### Scenario: A number behind a dash that is no episode
- **WHEN** the name of a release goes on with a resolution or a bit depth, as in S02E07-1080p or S02E07-10bit
- **THEN** it names one episode only

#### Scenario: Another episode with the same name on disk
- **WHEN** the built-in client has one name for the download and for one of another episode of the series, whatever its season, and has finished that one
- **THEN** nothing is stopped, started or removed
- **AND** if the list of that client can be read before the stop and not after it, the name still counts

### Requirement: The outcome of a removal is established
When Streamline does not clearly answer a removal, the server SHALL decide by the queue and the
history, and say "not known" if these cannot be read.

#### Scenario: Removed, but the answer was lost
- **WHEN** the download is in neither list afterwards, and its title is still in the library
- **THEN** it is reported as cancelled

#### Scenario: Its title was deleted at the same moment
- **WHEN** the download is in neither list afterwards, and its title is not found or cannot be read
- **THEN** it is not reported as cancelled, and the tool says that its torrent may still be in the client

#### Scenario: Still there
- **WHEN** the queue still has it
- **THEN** the tool says that the cancellation was not confirmed, that the download is still in the queue, and that its torrent and files may be deleted already, as Streamline removes those first

### Requirement: What became of the torrent is said
Streamline confirms a removal also when its download client did not remove the torrent. So the server
SHALL tell the two apart: `cancelled` or `replaced` means that the download has left Streamline's
queue, and `client_removal` says what is known of the torrent and its files. It SHALL be `confirmed`
only when the built-in client has neither the torrent nor files of it that are still to be deleted.
For every other value a `note` SHALL say it in words.

#### Scenario: Transmission, qBittorrent or Deluge
- **WHEN** a download in one of these is cancelled
- **THEN** `client_removal` is `not_confirmed`, because Streamline does not tell
- **AND** the client is not asked for anything more, so that one that hangs cannot cost the answer

#### Scenario: The built-in client could not delete the files
- **WHEN** the torrent is gone and its files are not
- **THEN** it is `files_pending`, and the note says that Streamline tries again, without the path

#### Scenario: The torrent stayed in the built-in client
- **WHEN** the built-in client still lists the torrent
- **THEN** it is `still_in_client`

#### Scenario: The built-in client cannot be read
- **WHEN** its list fails, is incomplete, or is still being restored
- **THEN** it is `not_confirmed`

### Requirement: Files that two downloads share
Two torrents with one name on disk write to the same files, and removing one takes the other's. Only the built-in client tells
these names. The server SHALL say in the `note` what other downloads of the title may have lost, and in `shared_files` for the
one in the queue `same` or `unknown`, for one that was imported before `imported`. When more than one value holds,
`shared_files` SHALL have the gravest and `also_shared` the others.

#### Scenario: A replacement beside one that was imported before
- **WHEN** the old download is replaced, and another one of the title was imported before
- **THEN** the note tells both, that the new download may have lost files and that the imported one can no longer share its own

#### Scenario: Cancelling beside another download of the title
- **WHEN** the names are not known and the other one is proved to be unfinished
- **THEN** the download is cancelled, and the note says that common files could not be ruled out and the other one may fail

#### Scenario: The names are known to be the same
- **WHEN** the built-in client gives both downloads one name and the other one is proved to be unfinished
- **THEN** the download is cancelled, and the note says that the other one loses its files as well

### Requirement: Other episodes that may share files
Beside a download of another episode of a season that both have, of which nothing is known to be shared, the server SHALL NOT refuse. It SHALL
say in the `note` that it may have lost files, with its ID or, of several, their number, and give `season` in `shared_files`, or in `also_shared` when
`shared_files` has another value.

#### Scenario: Another episode of the season in a client that tells no names
- **WHEN** it is in the queue, also finished or not readable, or its import has failed
- **THEN** the download is cancelled or replaced, and the note has the ID of the other one and says that common files could not be ruled out

#### Scenario: Before a replacement is chosen
- **WHEN** the alternatives are asked for while another episode of the season is in the queue
- **THEN** the note says that its files may go as well

#### Scenario: Where it would tell nothing
- **WHEN** the other episode was imported, its download failed and left no files or all of its episodes were imported since, or the names are known to differ
- **THEN** nothing is said of it

### Requirement: Other releases for a running download
`download_alternatives` SHALL list releases that can take over, start nothing, and tell what it left
out and why: the current release, one in the queue, failed in the last 30 days or blocklisted, a
trailer or sample, one that names another year, one without seeders, one that the profile refuses,
one over the size limit, one of unknown size, or one beyond the first 15. Its choices work only for
this download.

#### Scenario: One of the lists cannot be read
- **WHEN** the queue, the history, the title or a list of blocked releases that exists cannot be read
- **THEN** the tool gives an error, not a list with too few exclusions

#### Scenario: Streamline 4.2.0
- **WHEN** this version does not tell which releases are blocked
- **THEN** the list is given with a `blocklist_note` that says so

#### Scenario: Some are too large
- **WHEN** releases were left out because of the limit
- **THEN** the reason names the limit in force, and `left_out_by_size` tells who can change it

#### Scenario: Many were left out
- **WHEN** more than 30 releases were left out
- **THEN** 30 are listed, and `excluded_count` has the whole number

### Requirement: What can be replaced
The server SHALL replace only the download of a movie or of a single episode whose title has no file
yet. For everything else it SHALL answer `NOT_REPLACEABLE` before it changes anything.

#### Scenario: A season pack, or a title that has a file
- **WHEN** its alternatives are asked for
- **THEN** the releases are shown without IDs, with `replaceable: false` and the reason

#### Scenario: No torrent, or files uploaded by hand
- **WHEN** Streamline names no torrent for the entry, or a person uploaded its files
- **THEN** the answer begins with `NOT_REPLACEABLE`, and no releases are searched

#### Scenario: Another download of the title has finished
- **WHEN** the old download could not be cancelled beside it, see "Only unfinished downloads are cancelled"
- **THEN** the answer begins with `NOT_REPLACEABLE`, and nothing is started

#### Scenario: Another download of the title may have finished
- **WHEN** another download of the title is not proved to be unfinished or has failed, see "Other downloads of the title"
- **THEN** nothing is started, and the tool says so, which one stands in the way and when to try again

#### Scenario: It cannot be found out
- **WHEN** it is not clear whether Streamline lets this download be replaced
- **THEN** the tool gives an error that says so, and changes nothing

### Requirement: The new download starts first
`replace_download` SHALL check that the key may do this and that the download client answers, start
the chosen release, find it in the queue, and only then cancel the old download, with the same proof
and the same report on its torrent as `cancel_download`. It SHALL keep the
old one whenever the new one is not certain.

#### Scenario: Both steps are done
- **WHEN** the new download is in the queue without an error and the old one was cancelled
- **THEN** the status is `replaced`, `client_removal` says what became of the old torrent, and a note says if common files could not be ruled out

#### Scenario: Nothing was started
- **WHEN** the key may not cancel, the download client does not answer, or Streamline refuses the release
- **THEN** the tool gives an error and the old download runs on

#### Scenario: It is not known whether the new one started
- **WHEN** the answer to the start is lost or is not Streamline's
- **THEN** the status is `unconfirmed` and the old download is left as it was

#### Scenario: The new one is there, the old one stays
- **WHEN** the new download is not found with certainty, has left the queue again, has an error, would lose its files, or the old one cannot be cancelled or is not proved to be unfinished
- **THEN** the status is `started_old_kept`, and the note gives the reason

#### Scenario: Another download of the title can no longer be proved unfinished
- **WHEN** that was proved before the start and is not when the old one is to be removed
- **THEN** the status is `started_old_kept`, and the note gives the reason

#### Scenario: The new one shows no speed yet
- **WHEN** the release that this call has started is in the queue, and nothing shows whether it is unfinished
- **THEN** it does not stand in the way, as it holds only what was loaded since the call began; if it has finished unseen and has the file names of the old one, that is deleted with it

#### Scenario: The new one has finished at once
- **WHEN** the new download is seen to have finished, and the names are not known to differ
- **THEN** the old one is not removed, and the status is `started_old_kept`

#### Scenario: The old one had already gone
- **WHEN** the old download left the queue without this call
- **THEN** the status is `started_old_gone` and not `replaced`, and the note says if its torrent may still be in the client

#### Scenario: It is not known whether the old one was cancelled
- **WHEN** the answer to the cancellation is lost or is a failure, and the lists cannot settle it or still have the old one
- **THEN** the status is `started_old_unknown`, and the note leaves the decision to the person
