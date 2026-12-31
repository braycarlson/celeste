# celeste colors

The mark has a crescent, two waves and a tail. The color files are for a light background. Use a mono file on a dark background.

## Gradient

The number after each color is its offset. The coordinates are in the 377-unit grid of the mark.

| Shape | Direction | Stops |
|---|---|---|
| Crescent | Radial from (47, 47) with a radius of 405 | `#86D3E8` at 0, `#3E9FC9` at 0.333, `#17669A` at 0.667, `#0D4A76` at 1 |
| Teal wave | From (9, 236) to (349, 330) | `#BDF1EA` at 0, `#86E0D6` at 0.333, `#3CC0B6` at 0.667, `#1A9AA0` at 1 |
| Blue wave | From (47, 273) to (254, 377) | `#5FB0D6` at 0, `#2E83B6` at 0.5, `#145A8C` at 1 |
| Tail | From (213, 139) to (213, 330) | `#3A8DC0` at 0, `#114B7C` at 0.5, `#072B4D` at 1 |
| Icon tile | From top to bottom | `#FCF8F5` at 0, `#F0E8E0` at 1 |

The crescent and the blue wave have a shadow below the teal wave. The tail has a shadow above the water. A shadow is the last color of the shape at an opacity of 0.42, and it is 27.5 units wide.

| Use | Color |
|---|---|
| Wordmark | `#0D2A46` |
| Background | `#FCF8F5` |

## Flat

In a flat file, each shape has one color.

| Use | Color |
|---|---|
| Crescent | `#036284` |
| Teal wave | `#09B5A9` |
| Blue wave | `#0486A6` |
| Tail | `#03395E` |
| Wordmark | `#0D2A46` |
| Background | `#FCF8F5` |

## Mono

A mono file uses `currentColor`, unless its name includes a background. If the SVG is inline, it has the color of the text around it.

| Use | Color |
|---|---|
| Artwork on a dark background | `#FFFFFF` |
| Artwork on a light background | `#0A121A` |
| Background | `#0A121A` |
| Icon tile | `#152330` at the top, `#0A121A` at the bottom |
