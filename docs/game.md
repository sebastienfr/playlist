# The game

What Délit de playlist is, how it plays and how it should feel. How it is built, and why, is in
[the plan](plans/2026-12-24-1304-feat-party-game-plan.md).

## The idea

Friends gather in one room, in front of a TV, each with a phone. Everyone has secretly picked one song per theme, such as
"Ta chanson inavouable". A song plays, and the room has to work out who picked it: that player is the culprit. The fun is
in listening, accusing and explaining, so the app stays out of the way of the conversation.

3 to 20 people play, the host included.

## An evening

1. **Before.** The host creates an evening, chooses the mode, classic or timer, chooses 6 themes or writes new ones, which come back on the next evenings, chooses how many songs each
   player will be the culprit for (1 to 6), and opens it. Guests join with the code or the QR code, then fill their
   list whenever they like. Songs come from Spotify, or are written by hand, title and artist, when Spotify is no help.
   A player cannot use the same song for two themes.
2. **Lobby.** The TV shows who is ready. The game can start with at least 3 players, once every list is sent.
3. **Listening.** The song plays on the TV, with its lyrics when they are known. Everyone gets the names of all the players
   and votes on their phone. A vote can be changed until the reveal, which comes after 30 seconds or when the host decides.
   In timer mode the first answer is final, and the reveal comes as soon as everyone has answered.
4. **Reveal.** The TV names the culprit, who voted for whom, the points and the running scores. The music goes on while
   the culprit explains the choice, then the next song follows after 10 seconds. The host can hold the game to hear more.
5. **Ranking.** A podium, then a rematch with the songs not played yet, for those who want more.

## Souvenirs

- **Pictures.** From the first song to the ranking, any player can take pictures with their phone. Each one shows on the TV for
  6 seconds, with the name of who took it, away from the song and its theme. The host finds them in the recap, during the
  game too, one by one or all in one file. An evening holds 200; they expire after a year, like the portraits.
- **Playlists.** After the ranking, the host can make one Spotify playlist per theme, from the TV or the recap, and the phones
  get the links. They hold only the songs played, since the others stay secret, and leave out those written by hand. After
  a rematch, the same button adds the new songs.

## Dealing the songs

- Everyone is the culprit equally often. A shared song may add one turn.
- Themes come up equally often, as far as the lists allow. The same theme or culprit twice in a row is avoided.
- Two players with the same song for the same theme share one round: both are culprits, and either name is a right answer.
  Nobody is warned while filling a list, since that would be a clue.
- A song that was played does not come back for that theme in a rematch.

A song written by hand has no cover, music or lyrics: the round runs the same, and the host may play it some other way. Two
players writing the same song share a round whatever the case, accents or punctuation. The same song found on Spotify by
one and written by the other makes two rounds.

## Timer mode

The host chooses it before opening the evening. The server measures each answer from the moment the TV reports that the
song started. A pause stops the clock and refuses answers. The culprit has to answer too, like everyone: the reveal waits
for it, so not answering would be a clue. When the time runs out without any answer, the culprit is revealed all the same.

## Points

Only the votes of players who are not culprits count. Culprits vote too, to hide in the crowd, but earn nothing by it.

| Who | When | Points |
|---|---|---|
| A voter, classic mode | names a culprit | 2 |
| A voter, timer mode | names a culprit | 5 in the first 6 seconds, then 1 less every 6 seconds, down to 1 |
| A culprit | found by at least one voter | 1 per voter misled |
| A culprit | found by nobody | 0 |

With 9 voters, a culprit found by 3 of them earns 6 points. Found by everyone, nobody is misled: 0 points. The gain grows with
the room, so that hiding well stays worth it with many players. The phones and the TV explain these rules at any time.

The best song is neither obvious nor impossible: it should make a few friends smile and mislead the others.

## What must stay true

- **The secret holds until the reveal.** No screen gives the culprit away, not even the host's, because the host plays too.
- **The room comes first.** The game runs without anyone touching the Mac. Only timer mode rewards speed, and the host can
  always hold the game, skip a song or finish early.
- **Nobody is stuck.** Someone who leaves can be set aside, someone who lost their page can take their seat back, and
  a missing photo, lyric or music player never stops the game.
- **An update never interrupts** someone typing, nor the music.

## Voice

The interface is in French and says "tu". It plays at being a light police investigation: "coupable", "fausse piste",
"explique-toi !". The words that matter for playing stay plain: "joueurs", "votes", "points". Messages say what to do next.

## Look

A record sleeve from a party long ago: a big vinyl, flat colours, thick dark outlines, no gradients.

| Colour | Value | Used for |
|---|---|---|
| Coral | `#ff7a59` | background |
| Plum | `#2b0d1e` | text and outlines |
| Cream | `#fff4de` | cards |
| Teal | `#006f73` | voting |
| Sun | `#ffd23f` | the theme's label, selection and reveal |

Titles are set in Shrikhand, everything else in Outfit. The TV screen is drawn at 1280 × 720 and scaled to fit; it must be
readable from the sofa. The phone is held in one hand: one task per screen, large buttons.
