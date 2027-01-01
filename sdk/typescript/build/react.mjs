import { transformAsync } from "@babel/core";
import published from "babel-plugin-react-compiler";

const { default: compiler } = published;

// React Compiler 1.0.0 loses a step of `++` in two places. A result that it
// keeps forgets the step of a local (react/react#38138), and a small function
// gets the new value of `box.next++` (react/react#35205).
function losesStep(path) {
  const target = path.node.argument;
  if (target.type === "MemberExpression") {
    return !path.node.prefix && !path.parentPath.isExpressionStatement();
  }
  const own = path.getFunctionParent();
  const name = own?.node.id?.name ?? own?.parent.id?.name ?? "";
  const isSmall = own?.getFunctionParent() && !/^(?:use)?[A-Z]/.test(name);
  const local = path.scope.getBinding(target.name)?.path;
  return local && !isSmall && !local.findParent((at) => at.isLoop());
}

// It calls `useRef()` only in the first render when the call stands in an
// object, a list or JSX (oxc-project/oxc#27422).
function losesRef({ node, parentPath }) {
  const { name, property } = node.callee;
  return (
    (property?.name ?? name) === "useRef" && !parentPath.isVariableDeclarator()
  );
}

// `waiting!.digest` in a small function says that the value is there once the
// function runs. It takes one that it gives to JSX or a hook for a function that
// may run at any time, and reads `waiting.digest` in every render.
function readsEarly(path) {
  const { node, parent } = path;
  const isRead =
    (parent.type === "MemberExpression" && parent.object === node) ||
    (parent.type === "VariableDeclarator" && parent.id.type !== "Identifier");
  const around = path.findParent(
    (at) => at.isFunction() || at.isTryStatement(),
  );
  return (
    isRead &&
    /^(?:Identifier|MemberExpression)$/.test(node.expression.type) &&
    around?.isFunction() &&
    around.getFunctionParent()
  );
}

// Babel 8 no longer counts a default value among the targets of an assignment.
// The compiler still asks for it that way and would leave out every component
// that gives a prop a default.
function reactCompiler(api, options, directory) {
  const { visitor, ...plugin } = compiler(api, options, directory);
  const { enter, exit } = visitor.Program;
  const { numericLiteral, parenthesizedExpression, sequenceExpression } =
    api.types;
  // The compiler passes over a function with parentheses in the first two
  // places. It does not look into `(0, waiting)` and compares the whole object.
  const prepare = {
    UpdateExpression(path) {
      if (losesStep(path)) {
        path.node.argument = parenthesizedExpression(path.node.argument);
      }
    },
    CallExpression(path) {
      if (losesRef(path)) {
        path.node.callee = parenthesizedExpression(path.node.callee);
      }
    },
    TSNonNullExpression(path) {
      if (readsEarly(path)) {
        path.replaceWith(
          sequenceExpression([numericLiteral(0), path.node.expression]),
        );
      }
    },
  };
  return {
    ...plugin,
    visitor: {
      Program: {
        enter(program, state) {
          program.traverse(prepare);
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

const environment = {
  // A context can hand out hooks. What it holds lives as long as the
  // window, so they are the same functions in every render.
  validateHooksUsage: false,
  // A component made inside a function loses that function's variables
  // when its own small functions move to the top of the module.
  enableFunctionOutlining: false,
};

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
        const refused = [];
        const logger = {
          logEvent(_file, { kind, detail }) {
            if (kind === "CompileError") refused.push(detail);
          },
        };
        const { code, map } = await transformAsync(source, {
          filename: id,
          babelrc: false,
          configFile: false,
          sourceMaps: true,
          parserOpts: { plugins: syntax },
          plugins: [[reactCompiler, { environment, logger }]],
        });
        for (const detail of refused) {
          this.warn(
            `React Compiler left a function as written: ${detail.reason}`,
            detail.primaryLocation()?.start,
          );
        }
        return { code, map };
      },
    },
  };
}
