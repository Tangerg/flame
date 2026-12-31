import { transformAsync } from "@babel/core";
import published from "babel-plugin-react-compiler";

const { default: compiler } = published;

// Babel 8 no longer counts a default value among the targets of an assignment.
// The compiler still asks for it that way and would leave out every component
// that gives a prop a default.
function reactCompiler(api, options, directory) {
  const { visitor, ...plugin } = compiler(api, options, directory);
  const { enter, exit } = visitor.Program;
  return {
    ...plugin,
    visitor: {
      Program: {
        enter(program, state) {
          const paths = Object.getPrototypeOf(program);
          const { isLVal } = paths;
          paths.isLVal = function (match) {
            return this.isAssignmentPattern(match) || isLVal.call(this, match);
          };
          try {
            enter.call(this, program, state);
          } finally {
            paths.isLVal = isLVal;
          }
        },
        exit,
      },
    },
  };
}

/** For a build with a Babel pass of its own, where it stands first. */
export const reactCompilerPlugin = [
  reactCompiler,
  {
    environment: {
      // A context can hand out hooks. What it holds lives as long as the
      // window, so they are the same functions in every render.
      validateHooksUsage: false,
      // A component made inside a function loses that function's variables
      // when its own small functions move to the top of the module.
      enableFunctionOutlining: false,
    },
  },
];

/** Lets components and hooks render again only for what they read. */
export function compileReact() {
  return {
    name: "flame-react-compiler",
    enforce: "pre",
    transform: {
      filter: {
        id: { include: /\.[jt]sx?$/, exclude: /[/\\]node_modules[/\\]/ },
        code: /\buse[A-Z]|<[A-Za-z>]/,
      },
      async handler(source, id) {
        const syntax = id.endsWith("x") ? ["jsx"] : [];
        if (/\.tsx?$/.test(id)) syntax.push("typescript");
        const { code, map } = await transformAsync(source, {
          filename: id,
          babelrc: false,
          configFile: false,
          sourceMaps: true,
          parserOpts: { plugins: syntax },
          plugins: [reactCompilerPlugin],
        });
        return { code, map };
      },
    },
  };
}
